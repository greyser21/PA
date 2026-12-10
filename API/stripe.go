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

func registerStripe(mux *http.ServeMux, cfg Config) {
	tr := map[string][2]string{
		"buy": {"Acheter", "Buy"}, "subscribe": {"Abonnement premium", "Premium subscription"},
		"payment_ok":     {"Paiement reçu, confirmation en cours.", "Payment received, confirmation in progress."},
		"payment_cancel": {"Paiement annulé.", "Payment cancelled."},
	}
	for k, v := range tr {
		db.Exec("INSERT IGNORE INTO translations VALUES('fr',?,?),('en',?,?)", k, v[0], k, v[1])
	}

	mux.HandleFunc("POST /api/paiements/checkout", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var b struct {
			Type string
			ID   int
		}
		json.NewDecoder(r.Body).Decode(&b)
		var email, role, cust string
		db.QueryRow("SELECT email,role,IFNULL(stripe_customer_id,'') FROM users WHERE id=?", uid).Scan(&email, &role, &cust)

		var titre string
		var prix, taux float64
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
			taux = cfg.Stripe.CommissionPct
		case "formation":
			if role != "particulier" && role != "professionnel" {
				out(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			if db.QueryRow("SELECT titre,prix FROM activites WHERE id=? AND statut='validee' AND prix>0", b.ID).Scan(&titre, &prix) != nil {
				out(w, 404, map[string]string{"error": "not found"})
				return
			}
		case "abonnement":
			if role != "professionnel" {
				out(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			titre, prix = "Abonnement premium UpcycleConnect", cfg.Stripe.PremiumEUR
		default:
			out(w, 400, map[string]string{"error": "type"})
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

		tt := map[string]string{"objet": "achat_objet", "formation": "formation", "abonnement": "abonnement"}[b.Type]
		commission := math.Round(prix*taux) / 100
		res, _ := db.Exec("INSERT INTO transactions(user_id,type,reference_id,montant,taux_commission,commission) VALUES(?,?,?,?,?,?)",
			uid, tt, b.ID, prix, taux, commission)
		tid, _ := res.LastInsertId()
		tids := strconv.FormatInt(tid, 10)

		f := url.Values{}
		f.Set("mode", "payment")
		if b.Type == "abonnement" {
			f.Set("mode", "subscription")
			f.Set("line_items[0][price_data][recurring][interval]", "month")
		}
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
		Subscription  string `json:"subscription"`
		Metadata      map[string]string
	}
	json.Unmarshal(raw, &o)
	switch typ {
	case "checkout.session.completed":
		if o.PaymentStatus != "paid" {
			return nil
		}
		tid, _ := strconv.Atoi(o.Metadata["transaction_id"])
		var uid, ref int
		var tt string
		var montant float64
		if err := db.QueryRow("SELECT user_id,type,IFNULL(reference_id,0),montant FROM transactions WHERE id=?", tid).Scan(&uid, &tt, &ref, &montant); err != nil {
			return err
		}
		db.Exec("UPDATE transactions SET statut='paye',stripe_payment_id=? WHERE id=?", o.PaymentIntent, tid)
		switch tt {
		case "formation":
			db.Exec("INSERT INTO inscriptions(user_id,activite_id,paye) VALUES(?,?,1) ON DUPLICATE KEY UPDATE paye=1", uid, ref)
		case "achat_objet":
			db.Exec("UPDATE annonces SET statut='vendue' WHERE id=?", ref)
		case "abonnement":
			db.Exec("INSERT INTO abonnements(user_id,formule,prix_mensuel,debut,stripe_subscription_id) VALUES(?,'premium',?,CURDATE(),?)", uid, montant, o.Subscription)
		}
	case "invoice.payment_failed":
		db.Exec("UPDATE abonnements SET statut='impaye' WHERE stripe_subscription_id=?", o.Subscription)
	case "customer.subscription.deleted":
		db.Exec("UPDATE abonnements SET statut='resilie',fin=CURDATE() WHERE stripe_subscription_id=?", o.ID)
	}
	return nil
}
