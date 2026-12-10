package main

import (
	"net/http"
)

const actCols = `a.id,a.type,a.titre,a.description,a.prix,a.places,a.debut,a.lieu,a.statut,
	(SELECT COUNT(*) FROM inscriptions i WHERE i.activite_id=a.id) inscrits,
	IFNULL((SELECT CONCAT(IFNULL(u.prenom,''),' ',IFNULL(u.nom,'')) FROM users u WHERE u.id=a.animateur_id),'') animateur`

var actTypes = map[string]bool{"formation": true, "atelier": true, "evenement": true, "service": true}

type actBody struct {
	Type, Titre, Description, Debut, Lieu string
	Prix                                  float64
	Places                                int
}

func (b actBody) valid() bool {
	return actTypes[b.Type] && b.Titre != "" && b.Debut != "" && b.Prix >= 0 && b.Places >= 0
}

func registerCatalogue(mux *http.ServeMux) {
	// Catalogue public : activités validées à venir
	mux.HandleFunc("GET /api/activites", func(w http.ResponseWriter, r *http.Request) {
		uid, _ := who(r)
		res := rows("SELECT " + actCols + " FROM activites a WHERE a.statut='validee' AND (a.debut IS NULL OR a.debut>=NOW()) ORDER BY a.debut")
		if uid != 0 {
			mine := map[int]bool{}
			for _, m := range rows("SELECT activite_id FROM inscriptions WHERE user_id=? AND paye=1", uid) {
				mine[intv(m["activite_id"])] = true
			}
			for _, a := range res {
				a["inscrit"] = mine[intv(a["id"])]
			}
		}
		out(w, 200, res)
	})

	// Un salarié propose une activité (soumise à validation) ; un admin la publie directement
	mux.HandleFunc("POST /api/activites", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 || (role != "salarie" && role != "admin") {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		var b actBody
		body(r, &b)
		if !b.valid() {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		statut := "en_attente"
		if role == "admin" {
			statut = "validee"
		}
		db.Exec("INSERT INTO activites(animateur_id,type,titre,description,prix,places,debut,lieu,statut) VALUES(?,?,?,?,?,?,?,?,?)",
			uid, b.Type, b.Titre, b.Description, b.Prix, b.Places, b.Debut, b.Lieu, statut)
		if statut == "en_attente" {
			notifyRole("admin", "Activité à valider", "Nouvelle activité proposée : "+b.Titre)
		}
		out(w, 201, map[string]string{"ok": statut})
	})

	mux.HandleFunc("GET /api/salarie/activites", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "salarie"); uid != 0 {
			out(w, 200, rows("SELECT "+actCols+" FROM activites a WHERE a.animateur_id=? ORDER BY a.id DESC", uid))
		}
	})
	// Modifier : repasse en validation (le salarié ne modifie que les siennes)
	mux.HandleFunc("PUT /api/salarie/activites/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "salarie")
		if uid == 0 {
			return
		}
		var b actBody
		body(r, &b)
		if !b.valid() {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE activites SET type=?,titre=?,description=?,prix=?,places=?,debut=?,lieu=?,statut='en_attente' WHERE id=? AND animateur_id=?",
			b.Type, b.Titre, b.Description, b.Prix, b.Places, b.Debut, b.Lieu, r.PathValue("id"), uid)
		notifyRole("admin", "Activité à valider", "Activité modifiée : "+b.Titre)
		out(w, 200, map[string]string{"ok": "pending"})
	})
	// Supprimer : refusé s'il existe des inscriptions payées
	mux.HandleFunc("DELETE /api/salarie/activites/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "salarie")
		if uid == 0 {
			return
		}
		var n int
		db.QueryRow("SELECT COUNT(*) FROM inscriptions WHERE activite_id=? AND paye=1", r.PathValue("id")).Scan(&n)
		if n > 0 {
			out(w, 409, map[string]string{"error": "enrolled"})
			return
		}
		db.Exec("DELETE FROM inscriptions WHERE activite_id=?", r.PathValue("id"))
		db.Exec("DELETE FROM activites WHERE id=? AND animateur_id=?", r.PathValue("id"), uid)
		out(w, 200, map[string]string{"ok": "deleted"})
	})
	// Liste des inscrits à une de ses activités
	mux.HandleFunc("GET /api/salarie/activites/{id}/inscrits", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 || (role != "salarie" && role != "admin") {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		out(w, 200, rows(`SELECT u.email,IFNULL(u.prenom,'') prenom,IFNULL(u.nom,'') nom,i.created FROM inscriptions i
			JOIN users u ON u.id=i.user_id JOIN activites a ON a.id=i.activite_id
			WHERE i.activite_id=? AND i.paye=1 AND (a.animateur_id=? OR ?='admin') ORDER BY i.created`, r.PathValue("id"), uid, role))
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
		var owner int
		var titre string
		db.QueryRow("SELECT IFNULL(animateur_id,0),titre FROM activites WHERE id=?", r.PathValue("id")).Scan(&owner, &titre)
		if st == "validee" {
			notify(owner, "Activité validée", "Votre activité « "+titre+" » est publiée au catalogue.")
		} else {
			notify(owner, "Activité refusée", "Votre activité « "+titre+" » a été refusée.")
		}
		out(w, 200, map[string]string{"ok": st})
	})

	// Inscription gratuite directe ; si l'activité est payante, 402 => le site enchaîne sur le paiement
	mux.HandleFunc("POST /api/activites/{id}/inscription", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var prix float64
		var places, inscrits, deja int
		if db.QueryRow(`SELECT prix,places,(SELECT COUNT(*) FROM inscriptions WHERE activite_id=a.id AND paye=1),
			(SELECT COUNT(*) FROM inscriptions WHERE activite_id=a.id AND user_id=? AND paye=1)
			FROM activites a WHERE id=? AND statut='validee' AND (debut IS NULL OR debut>=NOW())`,
			uid, r.PathValue("id")).Scan(&prix, &places, &inscrits, &deja) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		if deja > 0 {
			out(w, 409, map[string]string{"error": "already"})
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
		notify(uid, "Inscription confirmée", "Vous êtes inscrit(e). Retrouvez l'activité dans votre planning.")
		out(w, 201, map[string]string{"ok": "enrolled"})
	})
	// Annulation : seulement pour les activités gratuites (pas de remboursement géré)
	mux.HandleFunc("DELETE /api/activites/{id}/inscription", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var prix float64
		if db.QueryRow("SELECT prix FROM activites WHERE id=?", r.PathValue("id")).Scan(&prix) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		if prix > 0 {
			out(w, 409, map[string]string{"error": "paid"})
			return
		}
		db.Exec("DELETE FROM inscriptions WHERE user_id=? AND activite_id=?", uid, r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "cancelled"})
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
