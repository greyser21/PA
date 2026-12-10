package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var roles = map[string]bool{"particulier": true, "professionnel": true, "salarie": true, "admin": true}
var langRe = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

func registerAdmin(mux *http.ServeMux) {
	// ---------- Utilisateurs
	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		q := r.URL.Query()
		where, args := "1=1", []any{}
		if roles[q.Get("role")] {
			where += " AND role=?"
			args = append(args, q.Get("role"))
		}
		if s := q.Get("q"); s != "" {
			where += " AND (email LIKE ? OR prenom LIKE ? OR nom LIKE ?)"
			args = append(args, "%"+s+"%", "%"+s+"%", "%"+s+"%")
		}
		out(w, 200, rows("SELECT id,email,role,IFNULL(prenom,'') prenom,IFNULL(nom,'') nom,actif,created FROM users WHERE "+where+" ORDER BY id", args...))
	})
	// Création d'un compte avec n'importe quel profil (seul moyen de créer salariés et admins)
	mux.HandleFunc("POST /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct{ Email, Password, Role, Prenom, Nom string }
		body(r, &b)
		b.Email = strings.TrimSpace(strings.ToLower(b.Email))
		if !roles[b.Role] || !strings.Contains(b.Email, "@") || len(b.Password) < 6 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		h, _ := bcrypt.GenerateFromPassword([]byte(b.Password), 10)
		if _, err := db.Exec("INSERT INTO users(email,password,role,prenom,nom) VALUES(?,?,?,?,?)", b.Email, string(h), b.Role, strings.TrimSpace(b.Prenom), strings.TrimSpace(b.Nom)); err != nil {
			out(w, 409, map[string]string{"error": "exists"})
			return
		}
		out(w, 201, map[string]string{"ok": "created"})
	})
	mux.HandleFunc("PUT /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		me := need(w, r, "admin")
		if me == 0 {
			return
		}
		var b struct {
			Email, Role, Prenom, Nom, Password string
			Actif                              bool
		}
		body(r, &b)
		id, _ := strconv.Atoi(r.PathValue("id"))
		b.Email = strings.TrimSpace(strings.ToLower(b.Email))
		if !roles[b.Role] || !strings.Contains(b.Email, "@") || (b.Password != "" && len(b.Password) < 6) {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		if id == me && (b.Role != "admin" || !b.Actif) { // un admin ne peut pas se retirer ses propres droits
			out(w, 409, map[string]string{"error": "self"})
			return
		}
		if _, err := db.Exec("UPDATE users SET email=?,role=?,prenom=?,nom=?,actif=? WHERE id=?", b.Email, b.Role, b.Prenom, b.Nom, b.Actif, id); err != nil {
			out(w, 409, map[string]string{"error": "exists"})
			return
		}
		if b.Password != "" {
			h, _ := bcrypt.GenerateFromPassword([]byte(b.Password), 10)
			db.Exec("UPDATE users SET password=? WHERE id=?", string(h), id)
		}
		if !b.Actif {
			db.Exec("DELETE FROM sessions WHERE user_id=?", id)
		}
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("DELETE /api/admin/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		me := need(w, r, "admin")
		if me == 0 {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		if id == me {
			out(w, 409, map[string]string{"error": "self"})
			return
		}
		tx, err := db.Begin()
		if err != nil {
			out(w, 500, map[string]string{"error": "db"})
			return
		}
		tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
		if _, err := tx.Exec("DELETE FROM users WHERE id=?", id); err != nil { // clés étrangères : l'historique empêche la suppression
			tx.Rollback()
			out(w, 409, map[string]string{"error": "has data"})
			return
		}
		tx.Commit()
		out(w, 200, map[string]string{"ok": "deleted"})
	})

	// ---------- Compteurs de validations en attente
	mux.HandleFunc("GET /api/admin/validations", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		m := map[string]int{}
		for k, q := range map[string]string{
			"annonces":  "SELECT COUNT(*) FROM annonces WHERE statut='en_attente'",
			"depots":    "SELECT COUNT(*) FROM depots WHERE statut='en_attente'",
			"activites": "SELECT COUNT(*) FROM activites WHERE statut='en_attente'",
			"contrats":  "SELECT COUNT(*) FROM contrats WHERE statut='brouillon'",
		} {
			var n int
			db.QueryRow(q).Scan(&n)
			m[k] = n
		}
		out(w, 200, m)
	})

	// ---------- Contrats (admin) : brouillon -> actif (PDF généré) -> termine
	mux.HandleFunc("GET /api/admin/contrats", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT c.id,c.user_id,u.email,c.type,IFNULL(c.titre,'') titre,c.montant,c.debut,c.fin,c.statut,c.paye
				FROM contrats c JOIN users u ON u.id=c.user_id ORDER BY c.id DESC`))
		}
	})
	mux.HandleFunc("POST /api/admin/contrats", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct {
			User_id     int
			Type, Titre string
			Montant     float64
			Debut, Fin  string
		}
		body(r, &b)
		var n int
		db.QueryRow("SELECT COUNT(*) FROM users WHERE id=? AND role='professionnel'", b.User_id).Scan(&n)
		if n == 0 || (b.Type != "abonnement" && b.Type != "publicite" && b.Type != "partenariat") || b.Montant < 0 || b.Debut == "" || b.Fin == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO contrats(user_id,type,titre,montant,debut,fin,statut) VALUES(?,?,?,?,?,?,'brouillon')", b.User_id, b.Type, b.Titre, b.Montant, b.Debut, b.Fin)
		out(w, 201, map[string]string{"ok": "created"})
	})
	mux.HandleFunc("POST /api/admin/contrats/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		id := r.PathValue("id")
		var uid int
		var typ, titre, debut, fin, email string
		var montant float64
		if db.QueryRow(`SELECT c.user_id,c.type,IFNULL(c.titre,''),c.montant,c.debut,c.fin,u.email FROM contrats c JOIN users u ON u.id=c.user_id WHERE c.id=?`, id).
			Scan(&uid, &typ, &titre, &montant, &debut, &fin, &email) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		switch r.PathValue("action") {
		case "activer":
			res, _ := db.Exec("UPDATE contrats SET statut='actif' WHERE id=? AND statut='brouillon'", id)
			if n, _ := res.RowsAffected(); n == 0 {
				out(w, 409, map[string]string{"error": "state"})
				return
			}
			num := fmt.Sprintf("CT-%d-%06d", time.Now().Year(), intv(id))
			storeDocument(uid, "contrat", num, []string{"CONTRAT " + num, "UpcycleConnect - 174 rue La Fayette, 75010 Paris", "",
				"Client : " + email, "Type : " + typ, "Objet : " + titre, "Période : du " + debut + " au " + fin,
				fmt.Sprintf("Montant total : %.2f € TTC", montant), "",
				"Le présent contrat est conclu entre UpcycleConnect et le client désigné ci-dessus.",
				"Le paiement s'effectue en ligne depuis l'espace client."}, 0)
			notify(uid, "Contrat actif", "Votre contrat « "+titre+" » est actif. Le PDF est dans « Mes documents ».")
		case "terminer":
			db.Exec("UPDATE contrats SET statut='termine' WHERE id=? AND statut='actif'", id)
			notify(uid, "Contrat terminé", "Votre contrat « "+titre+" » est terminé.")
		case "refuser":
			db.Exec("DELETE FROM contrats WHERE id=? AND statut='brouillon'", id)
			notify(uid, "Demande de contrat refusée", "Votre demande « "+titre+" » n'a pas été retenue.")
		default:
			out(w, 400, map[string]string{"error": "action"})
			return
		}
		out(w, 200, map[string]string{"ok": "done"})
	})
	// Côté professionnel : voir ses contrats et en demander (publicité / partenariat)
	mux.HandleFunc("GET /api/contrats", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "professionnel"); uid != 0 {
			out(w, 200, rows("SELECT id,type,IFNULL(titre,'') titre,montant,debut,fin,statut,paye FROM contrats WHERE user_id=? ORDER BY id DESC", uid))
		}
	})
	mux.HandleFunc("POST /api/contrats", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "professionnel")
		if uid == 0 {
			return
		}
		var b struct {
			Type, Titre string
			Mensuel     float64
			Mois        int
		}
		body(r, &b)
		if (b.Type != "publicite" && b.Type != "partenariat") || strings.TrimSpace(b.Titre) == "" || b.Mensuel < 100 || b.Mensuel > 500 || b.Mois < 1 || b.Mois > 24 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		now := time.Now()
		db.Exec("INSERT INTO contrats(user_id,type,titre,montant,debut,fin,statut) VALUES(?,?,?,?,?,?,'brouillon')", uid, b.Type, b.Titre,
			b.Mensuel*float64(b.Mois), now.Format("2006-01-02"), now.AddDate(0, b.Mois, 0).Format("2006-01-02"))
		notifyRole("admin", "Contrat à valider", "Nouvelle demande de contrat : "+b.Titre)
		out(w, 201, map[string]string{"ok": "requested"})
	})

	// ---------- Finance
	mux.HandleFunc("GET /api/admin/finance", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		// chiffre d'affaires UpcycleConnect = commissions sur les ventes d'objets + montants des prestations (formations, contrats)
		const ca = "IF(type='achat_objet',commission,montant)"
		var total, commissions, reverser, charges float64
		var nb int
		db.QueryRow("SELECT IFNULL(SUM("+ca+"),0),IFNULL(SUM(IF(type='achat_objet',commission,0)),0),IFNULL(SUM(IF(type='achat_objet',montant-commission,0)),0),COUNT(*) FROM transactions WHERE statut='paye'").
			Scan(&total, &commissions, &reverser, &nb)
		db.QueryRow("SELECT IFNULL(SUM(montant),0) FROM charges").Scan(&charges)
		out(w, 200, map[string]any{
			"chiffre_affaires": total, "commissions": commissions, "a_reverser": reverser, "charges": charges, "resultat": total - charges, "transactions": nb,
			"par_type": rows("SELECT type,COUNT(*) nb,SUM(montant) montant,SUM(" + ca + ") revenu FROM transactions WHERE statut='paye' GROUP BY type"),
			"par_mois": rows("SELECT DATE_FORMAT(created,'%Y-%m') mois,SUM(" + ca + ") revenu FROM transactions WHERE statut='paye' GROUP BY mois ORDER BY mois DESC LIMIT 12"),
		})
	})
	mux.HandleFunc("GET /api/admin/transactions", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT t.id,u.email,t.type,t.montant,t.commission,t.statut,t.created FROM transactions t JOIN users u ON u.id=t.user_id ORDER BY t.id DESC LIMIT 200`))
		}
	})
	mux.HandleFunc("GET /api/admin/charges", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows("SELECT id,libelle,IFNULL(categorie,'') categorie,montant,date_charge FROM charges ORDER BY date_charge DESC,id DESC"))
		}
	})
	mux.HandleFunc("POST /api/admin/charges", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct {
			Libelle, Categorie, Date string
			Montant                  float64
		}
		body(r, &b)
		if strings.TrimSpace(b.Libelle) == "" || b.Montant <= 0 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		if b.Date == "" {
			b.Date = time.Now().Format("2006-01-02")
		}
		if _, err := db.Exec("INSERT INTO charges(libelle,categorie,montant,date_charge) VALUES(?,?,?,?)", b.Libelle, b.Categorie, b.Montant, b.Date); err != nil {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		out(w, 201, map[string]string{"ok": "created"})
	})
	mux.HandleFunc("DELETE /api/admin/charges/{id}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			db.Exec("DELETE FROM charges WHERE id=?", r.PathValue("id"))
			out(w, 200, map[string]string{"ok": "deleted"})
		}
	})

	// ---------- Conteneurs
	mux.HandleFunc("GET /api/admin/conteneurs", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT c.id,c.nom,c.adresse,c.capacite,c.actif,
				(SELECT COUNT(*) FROM depots d WHERE d.conteneur_id=c.id AND d.statut IN ('valide','depose')) occupes FROM conteneurs c ORDER BY c.id`))
		}
	})
	mux.HandleFunc("POST /api/admin/conteneurs", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct {
			Nom, Adresse string
			Capacite     int
		}
		body(r, &b)
		if strings.TrimSpace(b.Nom) == "" || b.Capacite < 1 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO conteneurs(nom,adresse,capacite) VALUES(?,?,?)", b.Nom, b.Adresse, b.Capacite)
		out(w, 201, map[string]string{"ok": "created"})
	})
	mux.HandleFunc("PUT /api/admin/conteneurs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct {
			Nom, Adresse string
			Capacite     int
			Actif        bool
		}
		body(r, &b)
		if strings.TrimSpace(b.Nom) == "" || b.Capacite < 1 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE conteneurs SET nom=?,adresse=?,capacite=?,actif=? WHERE id=?", b.Nom, b.Adresse, b.Capacite, b.Actif, r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("DELETE /api/admin/conteneurs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var n int
		db.QueryRow("SELECT COUNT(*) FROM depots WHERE conteneur_id=?", r.PathValue("id")).Scan(&n)
		if n > 0 {
			out(w, 409, map[string]string{"error": "in use"})
			return
		}
		db.Exec("DELETE FROM conteneurs WHERE id=?", r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "deleted"})
	})
	// Codes d'ouverture et codes-barres générés ; régénération possible tant que l'objet n'est pas récupéré
	mux.HandleFunc("GET /api/admin/codes", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT d.id,d.objet,d.statut,d.code_ouverture,d.code_barre,u.email,c.nom conteneur FROM depots d
				JOIN users u ON u.id=d.user_id LEFT JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.code_barre IS NOT NULL ORDER BY d.id DESC LIMIT 200`))
		}
	})
	mux.HandleFunc("POST /api/admin/depots/{id}/regenerer", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var n int
		db.QueryRow("SELECT COUNT(*) FROM depots WHERE id=? AND statut IN ('valide','depose')", r.PathValue("id")).Scan(&n)
		if n == 0 {
			out(w, 409, map[string]string{"error": "state"})
			return
		}
		if _, _, ok := newCodes(r.PathValue("id")); !ok {
			out(w, 500, map[string]string{"error": "codes"})
			return
		}
		out(w, 200, map[string]string{"ok": "regenerated"})
	})
	mux.HandleFunc("GET /api/admin/documents", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT d.id,d.type,d.nom,d.created,u.email FROM documents d JOIN users u ON u.id=d.user_id ORDER BY d.id DESC LIMIT 300`))
		}
	})

	// ---------- Notifications envoyées par l'admin
	mux.HandleFunc("POST /api/admin/notifications", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct {
			Cible, Titre, Message string
			User_id               int
		}
		body(r, &b)
		if strings.TrimSpace(b.Titre) == "" || strings.TrimSpace(b.Message) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		sent := 0
		switch b.Cible {
		case "particulier", "professionnel", "salarie":
			sent = notifyRole(b.Cible, b.Titre, b.Message)
		case "tous_clients":
			sent = notifyRole("particulier", b.Titre, b.Message) + notifyRole("professionnel", b.Titre, b.Message)
		case "utilisateur":
			var n int
			db.QueryRow("SELECT COUNT(*) FROM users WHERE id=?", b.User_id).Scan(&n)
			if n == 0 {
				out(w, 404, map[string]string{"error": "not found"})
				return
			}
			notify(b.User_id, b.Titre, b.Message)
			sent = 1
		default:
			out(w, 400, map[string]string{"error": "cible"})
			return
		}
		out(w, 200, map[string]any{"ok": "sent", "destinataires": sent})
	})
	mux.HandleFunc("GET /api/admin/notifications", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT n.id,n.titre,n.message,n.created,u.email FROM notifications n JOIN users u ON u.id=n.user_id ORDER BY n.id DESC LIMIT 50`))
		}
	})

	// ---------- Catalogue (gestion complète par l'admin)
	mux.HandleFunc("GET /api/admin/catalogue", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows("SELECT "+actCols+" FROM activites a ORDER BY a.debut DESC,a.id DESC"))
		}
	})
	mux.HandleFunc("PUT /api/admin/catalogue/{id}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b actBody
		body(r, &b)
		if !b.valid() {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE activites SET type=?,titre=?,description=?,prix=?,places=?,debut=?,lieu=? WHERE id=?", b.Type, b.Titre, b.Description, b.Prix, b.Places, b.Debut, b.Lieu, r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("DELETE /api/admin/catalogue/{id}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var n int
		db.QueryRow("SELECT COUNT(*) FROM inscriptions WHERE activite_id=? AND paye=1", r.PathValue("id")).Scan(&n)
		if n > 0 {
			out(w, 409, map[string]string{"error": "enrolled"})
			return
		}
		db.Exec("DELETE FROM inscriptions WHERE activite_id=?", r.PathValue("id"))
		db.Exec("DELETE FROM activites WHERE id=?", r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "deleted"})
	})

	// ---------- Traductions : modifier un texte, ajouter / supprimer une langue sans toucher au code
	mux.HandleFunc("GET /api/admin/traductions/{lang}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT f.k,f.v fr,IFNULL(t.v,'') v FROM translations f LEFT JOIN translations t ON t.k=f.k AND t.lang=? WHERE f.lang='fr' ORDER BY f.k`, r.PathValue("lang")))
		}
	})
	mux.HandleFunc("PUT /api/admin/traductions/{lang}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct{ K, V string }
		body(r, &b)
		if !langRe.MatchString(r.PathValue("lang")) || b.K == "" || len(b.V) > 500 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO translations(lang,k,v) VALUES(?,?,?) ON DUPLICATE KEY UPDATE v=VALUES(v)", r.PathValue("lang"), b.K, b.V)
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("POST /api/admin/langues", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct{ Code string }
		body(r, &b)
		if !langRe.MatchString(b.Code) {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		// la nouvelle langue démarre avec les textes français, à traduire ensuite
		db.Exec("INSERT IGNORE INTO translations(lang,k,v) SELECT ?,k,v FROM translations WHERE lang='fr'", b.Code)
		out(w, 201, map[string]string{"ok": "created"})
	})
	mux.HandleFunc("DELETE /api/admin/langues/{code}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		if r.PathValue("code") == "fr" {
			out(w, 409, map[string]string{"error": "base language"})
			return
		}
		db.Exec("DELETE FROM translations WHERE lang=?", r.PathValue("code"))
		out(w, 200, map[string]string{"ok": "deleted"})
	})
}
