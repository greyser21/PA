package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Appel REST à Stripe (sans SDK : moins de dépendances)
func stripePost(cfg Config, path string, f url.Values) (map[string]any, error) {
	req, _ := http.NewRequest("POST", "https://api.stripe.com/v1/"+path, strings.NewReader(f.Encode()))
	req.SetBasicAuth(cfg.Stripe.SecretKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stripe: %v", m["error"])
	}
	return m, nil
}

// Vérifie l'en-tête Stripe-Signature (HMAC-SHA256 de "t.payload", tolérance 5 min)
func verifySig(payload []byte, header, secret string) bool {
	var ts string
	var sigs []string
	for _, p := range strings.Split(header, ",") {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			continue
		}
		if kv[0] == "t" {
			ts = kv[1]
		} else if kv[0] == "v1" {
			sigs = append(sigs, kv[1])
		}
	}
	t, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || math.Abs(float64(time.Now().Unix()-t)) > 300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(payload)))
	exp := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(exp)) {
			return true
		}
	}
	return false
}

// stripeDemo : tant qu'aucune vraie clé Stripe n'est renseignée dans config.json, les paiements sont simulés
// (la transaction est marquée payée tout de suite). Dès qu'une clé "sk_test_..." ou "sk_live_..." est présente, Stripe est utilisé.
func stripeDemo(cfg Config) bool {
	k := cfg.Stripe.SecretKey
	return !strings.HasPrefix(k, "sk_") || strings.Contains(k, "REMPLACER")
}

func registerStripe(mux *http.ServeMux, cfg Config) {
	// Création d'une session Stripe Checkout (encaissement simple : tout est encaissé par UpcycleConnect)
	mux.HandleFunc("POST /api/paiements/checkout", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 {
			out(w, 401, map[string]string{"error": "auth"})
			return
		}
		var b struct {
			Type string
			ID   int
		}
		body(r, &b)
		var email, cust string
		db.QueryRow("SELECT email,IFNULL(stripe_customer_id,'') FROM users WHERE id=?", uid).Scan(&email, &cust)

		var titre string
		var prix, taux float64
		tt := ""
		switch b.Type {
		case "objet":
			if role != "professionnel" {
				out(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			if db.QueryRow("SELECT titre,prix FROM annonces WHERE id=? AND statut='validee' AND type='vente' AND user_id<>?", b.ID, uid).Scan(&titre, &prix) != nil {
				out(w, 404, map[string]string{"error": "not found"})
				return
			}
			taux, tt = cfg.Stripe.CommissionPct, "achat_objet"
		case "formation":
			if role != "particulier" && role != "professionnel" {
				out(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			if db.QueryRow("SELECT titre,prix FROM activites WHERE id=? AND statut='validee' AND prix>0 AND (debut IS NULL OR debut>=NOW())", b.ID).Scan(&titre, &prix) != nil {
				out(w, 404, map[string]string{"error": "not found"})
				return
			}
			tt = "formation"
		case "contrat":
			if role != "professionnel" {
				out(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			if db.QueryRow("SELECT IFNULL(titre,'Contrat'),montant FROM contrats WHERE id=? AND user_id=? AND statut='actif' AND paye=0 AND montant>0", b.ID, uid).Scan(&titre, &prix) != nil {
				out(w, 404, map[string]string{"error": "not found"})
				return
			}
			tt = "publicite"
		default:
			out(w, 400, map[string]string{"error": "type"})
			return
		}
		commission := math.Round(prix*taux) / 100
		res, _ := db.Exec("INSERT INTO transactions(user_id,type,reference_id,montant,taux_commission,commission) VALUES(?,?,?,?,?,?)",
			uid, tt, b.ID, prix, taux, commission)
		tid, _ := res.LastInsertId()
		tids := strconv.FormatInt(tid, 10)

		if stripeDemo(cfg) { // mode démonstration : pas d'appel à Stripe
			if err := fulfil(int(tid), "demo_"+tids); err != nil {
				out(w, 500, map[string]string{"error": "payment"})
				return
			}
			out(w, 200, map[string]any{"url": cfg.Stripe.BaseURL + "/paiement/succes?demo=1"})
			return
		}

		if cust == "" {
			c, err := stripePost(cfg, "customers", url.Values{"email": {email}})
			if err != nil {
				out(w, 502, map[string]string{"error": "stripe"})
				return
			}
			cust, _ = c["id"].(string)
			db.Exec("UPDATE users SET stripe_customer_id=? WHERE id=?", cust, uid)
		}
		f := url.Values{}
		f.Set("mode", "payment")
		f.Set("customer", cust)
		f.Set("client_reference_id", tids)
		f.Set("metadata[transaction_id]", tids)
		f.Set("success_url", cfg.Stripe.BaseURL+"/paiement/succes")
		f.Set("cancel_url", cfg.Stripe.BaseURL+"/paiement/annule")
		f.Set("line_items[0][quantity]", "1")
		f.Set("line_items[0][price_data][currency]", "eur")
		f.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(int64(math.Round(prix*100)), 10))
		f.Set("line_items[0][price_data][product_data][name]", titre)
		s, err := stripePost(cfg, "checkout/sessions", f)
		if err != nil {
			db.Exec("UPDATE transactions SET statut='echoue' WHERE id=?", tid)
			out(w, 502, map[string]string{"error": "stripe"})
			return
		}
		db.Exec("UPDATE transactions SET stripe_session_id=? WHERE id=?", s["id"], tid)
		out(w, 200, map[string]any{"url": s["url"]})
	})

	// Webhook : Stripe confirme les paiements ici (c'est la seule source de vérité en mode réel)
	mux.HandleFunc("POST /api/stripe/webhook", func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if !verifySig(payload, r.Header.Get("Stripe-Signature"), cfg.Stripe.WebhookSecret) {
			http.Error(w, "bad signature", 400)
			return
		}
		var ev struct {
			ID, Type string
			Data     struct{ Object json.RawMessage }
		}
		if json.Unmarshal(payload, &ev) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		// idempotence : un événement déjà traité est ignoré
		res, _ := db.Exec("INSERT IGNORE INTO stripe_events(id,type) VALUES(?,?)", ev.ID, ev.Type)
		if n, _ := res.RowsAffected(); n == 0 {
			w.WriteHeader(200)
			return
		}
		if err := handleStripeEvent(ev.Type, ev.Data.Object); err != nil {
			db.Exec("DELETE FROM stripe_events WHERE id=?", ev.ID) // Stripe réessaiera
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(200)
	})
}

func handleStripeEvent(typ string, raw json.RawMessage) error {
	var o struct {
		ID            string
		PaymentStatus string `json:"payment_status"`
		PaymentIntent string `json:"payment_intent"`
		Metadata      map[string]string
	}
	json.Unmarshal(raw, &o)
	tid, _ := strconv.Atoi(o.Metadata["transaction_id"])
	switch typ {
	case "checkout.session.completed":
		if o.PaymentStatus != "paid" || tid == 0 {
			return nil
		}
		return fulfil(tid, o.PaymentIntent)
	case "checkout.session.expired":
		db.Exec("UPDATE transactions SET statut='echoue' WHERE id=? AND statut='en_attente'", tid)
	}
	return nil
}

// fulfil : le paiement est confirmé -> transaction payée, effet métier, notifications, facture PDF envoyée par e-mail.
func fulfil(tid int, payment string) error {
	var uid, ref int
	var tt string
	var montant float64
	if err := db.QueryRow("SELECT user_id,type,IFNULL(reference_id,0),montant FROM transactions WHERE id=?", tid).Scan(&uid, &tt, &ref, &montant); err != nil {
		return err
	}
	res, err := db.Exec("UPDATE transactions SET statut='paye',stripe_payment_id=? WHERE id=? AND statut='en_attente'", payment, tid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // déjà traitée
	}
	switch tt {
	case "formation":
		db.Exec("INSERT INTO inscriptions(user_id,activite_id,paye) VALUES(?,?,1) ON DUPLICATE KEY UPDATE paye=1", uid, ref)
		notify(uid, "Inscription confirmée", "Votre paiement est reçu : vous êtes inscrit(e). Retrouvez l'activité dans votre planning.")
	case "achat_objet":
		r2, _ := db.Exec("UPDATE annonces SET statut='vendue' WHERE id=? AND statut='validee'", ref)
		if n, _ := r2.RowsAffected(); n == 0 { // l'objet a été vendu entre-temps : paiement à rembourser
			db.Exec("UPDATE transactions SET statut='echoue' WHERE id=?", tid)
			notifyRole("admin", "Paiement à rembourser", fmt.Sprintf("La transaction #%d concerne un objet déjà vendu.", tid))
			return nil
		}
		var seller int
		var titre string
		db.QueryRow("SELECT IFNULL(user_id,0),titre FROM annonces WHERE id=?", ref).Scan(&seller, &titre)
		notify(seller, "Objet vendu", "Votre annonce « "+titre+" » a été achetée.")
		notify(uid, "Achat confirmé", "Votre achat « "+titre+" » est confirmé.")
	case "publicite":
		db.Exec("UPDATE contrats SET paye=1 WHERE id=?", ref)
		notify(uid, "Paiement reçu", "Le paiement de votre contrat est confirmé.")
	}
	go createInvoice(tid, uid, tt, ref, montant)
	return nil
}
