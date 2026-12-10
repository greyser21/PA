package main

import (
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

func registerAccount(mux *http.ServeMux, cfg Config) {
	tr := map[string][2]string{
		"profile": {"Mon profil", "My profile"}, "documents": {"Mes documents", "My documents"}, "edit": {"Modifier", "Edit"}, "delete": {"Supprimer", "Delete"},
		"save": {"Enregistrer", "Save"}, "old_password": {"Ancien mot de passe", "Current password"}, "new_password": {"Nouveau mot de passe", "New password"},
		"firstname": {"Prénom", "First name"}, "lastname": {"Nom", "Last name"}, "invoice": {"Facture", "Invoice"},
		"mat_bois": {"Bois", "Wood"}, "mat_metal": {"Métal", "Metal"}, "mat_plastique": {"Plastique", "Plastic"}, "mat_tissu": {"Tissu", "Fabric"},
		"mat_verre": {"Verre", "Glass"}, "mat_carton": {"Carton / papier", "Cardboard / paper"}, "mat_autre": {"Autre", "Other"},
	}
	for k, v := range tr {
		db.Exec("INSERT IGNORE INTO translations VALUES('fr',?,?),('en',?,?)", k, v[0], k, v[1])
	}

	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			out(w, 200, rows("SELECT email,role,IFNULL(prenom,'') prenom,IFNULL(nom,'') nom FROM users WHERE id=?", uid)[0])
		}
	})
	mux.HandleFunc("PUT /api/me", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var b struct{ Email, Prenom, Nom string }
		body(r, &b)
		if b.Email == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		if _, err := db.Exec("UPDATE users SET email=?,prenom=?,nom=? WHERE id=?", b.Email, b.Prenom, b.Nom, uid); err != nil {
			out(w, 409, map[string]string{"error": "exists"})
			return
		}
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("POST /api/me/password", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var b struct{ Old, New string }
		body(r, &b)
		var h string
		db.QueryRow("SELECT password FROM users WHERE id=?", uid).Scan(&h)
		if len(b.New) < 6 || bcrypt.CompareHashAndPassword([]byte(h), []byte(b.Old)) != nil {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		nh, _ := bcrypt.GenerateFromPassword([]byte(b.New), 10)
		db.Exec("UPDATE users SET password=? WHERE id=?", string(nh), uid)
		out(w, 200, map[string]string{"ok": "saved"})
	})

	// Modifier une annonce la remet en validation (propriétaire uniquement, pas si déjà vendue)
	mux.HandleFunc("PUT /api/annonces/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier")
		if uid == 0 {
			return
		}
		var b struct {
			Titre, Description, Type, Materiau, Ville, Etat, Projet string
			Prix                                                    float64
		}
		body(r, &b)
		if b.Titre == "" || b.Ville == "" || !materiaux[b.Materiau] {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		if b.Type != "vente" || b.Prix < 0 {
			b.Type, b.Prix = "don", 0
		}
		if !etats[b.Etat] {
			b.Etat = "bon"
		}
		db.Exec("UPDATE annonces SET titre=?,description=?,type=?,materiau=?,ville=?,prix=?,etat=?,projet_potentiel=?,statut='en_attente' WHERE id=? AND user_id=? AND statut<>'vendue'",
			b.Titre, b.Description, b.Type, b.Materiau, b.Ville, b.Prix, b.Etat, b.Projet, r.PathValue("id"), uid)
		notifyRole("admin", "Annonce à valider", "Annonce modifiée : "+b.Titre)
		out(w, 200, map[string]string{"ok": "pending"})
	})
	mux.HandleFunc("DELETE /api/annonces/{id}", func(w http.ResponseWriter, r *http.Request) {
		if uid, role := who(r); uid != 0 {
			db.Exec("DELETE FROM annonces WHERE id=? AND statut<>'vendue' AND (user_id=? OR ?='admin')", r.PathValue("id"), uid, role)
			out(w, 200, map[string]string{"ok": "deleted"})
			return
		}
		out(w, 401, map[string]string{"error": "auth"})
	})
}
