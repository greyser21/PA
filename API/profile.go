package main

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Comptes de démarrage définis dans config.json ("seed") : créés s'ils n'existent pas, noms mis à jour sinon
func seedAccounts(cfg Config) {
	for _, u := range cfg.Seed {
		h, _ := bcrypt.GenerateFromPassword([]byte(u.Password), 10)
		db.Exec("INSERT INTO users(email,password,role,prenom,nom) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE prenom=VALUES(prenom), nom=VALUES(nom), role=VALUES(role)",
			u.Email, string(h), u.Role, u.Prenom, u.Nom)
	}
}

func registerProfile(mux *http.ServeMux, cfg Config) {
	seedAccounts(cfg)

	// Tableau de bord : les chiffres dépendent du profil connecté
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var email, role, prenom, nom string
		var tuto int
		db.QueryRow("SELECT email,role,IFNULL(prenom,''),IFNULL(nom,''),IFNULL(tutoriel_vu,0) FROM users WHERE id=?", uid).Scan(&email, &role, &prenom, &nom, &tuto)
		stats := []map[string]any{}
		add := func(key, q string, args ...any) {
			var n int
			db.QueryRow(q, args...).Scan(&n)
			stats = append(stats, map[string]any{"key": key, "value": n})
		}
		switch role {
		case "particulier":
			add("stat_my_ads", "SELECT COUNT(*) FROM annonces WHERE user_id=?", uid)
			add("stat_my_deposits", "SELECT COUNT(*) FROM depots WHERE user_id=?", uid)
			add("stat_my_bookings", "SELECT COUNT(*) FROM inscriptions i JOIN activites a ON a.id=i.activite_id WHERE i.user_id=? AND i.paye=1 AND a.debut>=NOW()", uid)
			add("stat_score", "SELECT IFNULL(FLOOR(SUM(dechets_evites_kg)*10+SUM(ressources_economisees)*2),0) FROM projets WHERE user_id=? AND statut='termine'", uid)
		case "professionnel":
			add("stat_available", "SELECT COUNT(*) FROM depots WHERE statut='depose'")
			add("stat_collected", "SELECT COUNT(*) FROM depots WHERE pro_id=?", uid)
			add("stat_my_projects", "SELECT COUNT(*) FROM projets WHERE user_id=?", uid)
			add("stat_score", "SELECT IFNULL(FLOOR(SUM(dechets_evites_kg)*10+SUM(ressources_economisees)*2),0) FROM projets WHERE user_id=? AND statut='termine'", uid)
			add("stat_my_contracts", "SELECT COUNT(*) FROM contrats WHERE user_id=? AND statut IN ('actif','brouillon')", uid)
		case "salarie":
			add("stat_my_activities", "SELECT COUNT(*) FROM activites WHERE animateur_id=?", uid)
			add("stat_upcoming", "SELECT COUNT(*) FROM activites WHERE animateur_id=? AND statut='validee' AND debut>=NOW()", uid)
			add("stat_my_posts", "SELECT COUNT(*) FROM contenus WHERE auteur_id=?", uid)
			add("stat_forum_topics", "SELECT COUNT(*) FROM forum_sujets WHERE cache=0")
		case "admin":
			add("stat_users", "SELECT COUNT(*) FROM users")
			add("stat_pending_ads", "SELECT COUNT(*) FROM annonces WHERE statut='en_attente'")
			add("stat_pending_deposits", "SELECT COUNT(*) FROM depots WHERE statut='en_attente'")
			add("stat_pending_activities", "SELECT COUNT(*) FROM activites WHERE statut='en_attente'")
			add("stat_pending_contracts", "SELECT COUNT(*) FROM contrats WHERE statut='brouillon'")
		}
		var unread int
		db.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id=? AND lue=0", uid).Scan(&unread)
		out(w, 200, map[string]any{"email": email, "role": role, "name": strings.TrimSpace(prenom + " " + nom), "stats": stats,
			"unread": unread, "tutoriel_vu": tuto == 1})
	})

	mux.HandleFunc("GET /api/mes-annonces", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			out(w, 200, rows("SELECT id,titre,type,materiau,ville,prix,statut,etat FROM annonces WHERE user_id=? ORDER BY id DESC", uid))
		}
	})

	// Détail : public si publiée/vendue, sinon réservé au propriétaire, à l'admin et aux salariés
	mux.HandleFunc("GET /api/annonces/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		res := rows(`SELECT id,titre,description,type,materiau,ville,prix,statut,IFNULL(etat,'') etat,IFNULL(projet_potentiel,'') projet_potentiel,created FROM annonces
			WHERE id=? AND (statut IN ('validee','vendue') OR user_id=? OR ?='admin' OR ?='salarie')`, r.PathValue("id"), uid, role, role)
		if len(res) == 0 {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		var owner int
		db.QueryRow("SELECT IFNULL(user_id,0) FROM annonces WHERE id=?", r.PathValue("id")).Scan(&owner)
		res[0]["mine"] = uid != 0 && owner == uid
		out(w, 200, res[0])
	})
}
