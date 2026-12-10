package main

import (
	"encoding/json"
	"net/http"
)

const actCols = `a.id,a.type,a.titre,a.description,a.prix,a.places,a.debut,a.lieu,a.statut,
	(SELECT COUNT(*) FROM inscriptions i WHERE i.activite_id=a.id) inscrits`

func registerCatalogue(mux *http.ServeMux) {
	db.Exec(`CREATE TABLE IF NOT EXISTS activites(id INT AUTO_INCREMENT PRIMARY KEY, animateur_id INT, type ENUM('formation','atelier','evenement') NOT NULL,
		titre VARCHAR(150), description TEXT, prix DECIMAL(8,2) DEFAULT 0, places INT DEFAULT 0, debut DATETIME, fin DATETIME, lieu VARCHAR(150),
		statut ENUM('brouillon','en_attente','validee','refusee') DEFAULT 'brouillon')`)
	db.Exec(`CREATE TABLE IF NOT EXISTS inscriptions(user_id INT, activite_id INT, paye TINYINT(1) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(user_id,activite_id))`)
	tr := map[string][2]string{
		"catalog": {"Catalogue", "Catalog"}, "planning": {"Planning", "Schedule"}, "my_activities": {"Mes activités", "My activities"},
		"admin_activities": {"Activités à valider", "Activities to review"}, "enroll": {"S'inscrire", "Enroll"}, "full": {"Complet", "Full"},
		"formation": {"Formation", "Training"}, "atelier": {"Atelier", "Workshop"}, "evenement": {"Événement", "Event"},
		"free": {"Gratuit", "Free"}, "location": {"Lieu", "Location"}, "activity_sent": {"Activité envoyée pour validation.", "Activity sent for review."},
	}
	for k, v := range tr {
		db.Exec("INSERT IGNORE INTO translations VALUES('fr',?,?),('en',?,?)", k, v[0], k, v[1])
	}

	mux.HandleFunc("GET /api/activites", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.statut='validee' AND (a.debut IS NULL OR a.debut>=NOW()) ORDER BY a.debut"))
	})

	// Un salarié propose une activité (soumise à validation) ; un admin la publie directement
	mux.HandleFunc("POST /api/activites", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 || (role != "salarie" && role != "admin") {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		var b struct {
			Type, Titre, Description, Debut, Lieu string
			Prix                                  float64
			Places                                int
		}
		json.NewDecoder(r.Body).Decode(&b)
		if (b.Type != "formation" && b.Type != "atelier" && b.Type != "evenement") || b.Titre == "" || b.Debut == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		statut := "en_attente"
		if role == "admin" {
			statut = "validee"
		}
		db.Exec("INSERT INTO activites(animateur_id,type,titre,description,prix,places,debut,lieu,statut) VALUES(?,?,?,?,?,?,?,?,?)",
			uid, b.Type, b.Titre, b.Description, b.Prix, b.Places, b.Debut, b.Lieu, statut)
		out(w, 201, map[string]string{"ok": statut})
	})
	mux.HandleFunc("GET /api/salarie/activites", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "salarie"); uid != 0 {
			out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.animateur_id=? ORDER BY a.id DESC", uid))
		}
	})
	mux.HandleFunc("GET /api/admin/activites", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.statut='en_attente' ORDER BY a.id"))
		}
	})
	mux.HandleFunc("POST /api/admin/activites/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		st := map[string]string{"valider": "validee", "refuser": "refusee"}[r.PathValue("action")]
		if st == "" {
			out(w, 400, map[string]string{"error": "action"})
			return
		}
		db.Exec("UPDATE activites SET statut=? WHERE id=? AND statut='en_attente'", st, r.PathValue("id"))
		out(w, 200, map[string]string{"ok": st})
	})

	// Inscription gratuite directe ; si l'activité est payante, 402 => le site enchaîne sur Stripe
	mux.HandleFunc("POST /api/activites/{id}/inscription", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var prix float64
		var places, inscrits int
		if db.QueryRow(`SELECT prix,places,(SELECT COUNT(*) FROM inscriptions WHERE activite_id=a.id) FROM activites a WHERE id=? AND statut='validee'`,
			r.PathValue("id")).Scan(&prix, &places, &inscrits) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		if inscrits >= places {
			out(w, 409, map[string]string{"error": "full"})
			return
		}
		if prix > 0 {
			out(w, 402, map[string]string{"error": "payment required"})
			return
		}
		db.Exec("INSERT IGNORE INTO inscriptions(user_id,activite_id,paye) VALUES(?,?,1)", uid, r.PathValue("id"))
		out(w, 201, map[string]string{"ok": "enrolled"})
	})

	// Planning selon le profil : réservations (client), activités animées (salarié), tout (admin)
	mux.HandleFunc("GET /api/planning", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 {
			out(w, 401, map[string]string{"error": "auth"})
			return
		}
		switch role {
		case "salarie":
			out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.animateur_id=? AND a.statut='validee' ORDER BY a.debut", uid))
		case "admin":
			out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.statut='validee' ORDER BY a.debut"))
		default:
			out(w, 200, rows("SELECT "+actCols+" FROM inscriptions i JOIN activites a ON a.id=i.activite_id WHERE i.user_id=? AND i.paye=1 ORDER BY a.debut", uid))
		}
	})
}
