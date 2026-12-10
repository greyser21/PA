package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Comptes de démarrage définis dans config.json ("seed") : créés s'ils n'existent pas, noms mis à jour sinon
func seedAccounts(cfg Config) {
	db.Exec("ALTER TABLE users ADD COLUMN IF NOT EXISTS prenom VARCHAR(60) NULL, ADD COLUMN IF NOT EXISTS nom VARCHAR(60) NULL")
	for _, u := range cfg.Seed {
		h, _ := bcrypt.GenerateFromPassword([]byte(u.Password), 10)
		db.Exec("INSERT INTO users(email,password,role,prenom,nom) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE prenom=VALUES(prenom), nom=VALUES(nom), role=VALUES(role)",
			u.Email, string(h), u.Role, u.Prenom, u.Nom)
	}
}

func registerProfile(mux *http.ServeMux, cfg Config) {
	seedAccounts(cfg)
	tr := map[string][2]string{
		"hero_title": {"Que faire de vos objets et matériaux ?", "What to do with your items and materials?"},
		"hero_sub": {"Donnez, récupérez et transformez : la plateforme qui relie particuliers, artisans et équipes autour de l'upcycling.", "Give, collect and transform: the platform connecting individuals, craftspeople and teams around upcycling."},
		"spaces_title": {"Mes espaces", "My spaces"},
		"sp_user": {"Particulier", "Individual"},
		"sp_user_d": {"Déposez des objets, publiez des annonces, suivez votre impact.", "Drop off items, post listings, track your impact."},
		"sp_pro": {"Professionnel & artisan", "Professional & craftsperson"},
		"sp_pro_d": {"Récupérez des matériaux, gérez vos abonnements et vos projets.", "Collect materials, manage your subscriptions and projects."},
		"sp_staff": {"Salarié", "Employee"},
		"sp_staff_d": {"Animez formations, ateliers, conseils et forums.", "Run trainings, workshops, tips and forums."},
		"sp_admin": {"Administration", "Administration"},
		"sp_admin_d": {"Validez, gérez les utilisateurs et suivez l'activité.", "Review, manage users and follow activity."},
		"space": {"Mon espace", "My space"}, "users": {"Utilisateurs", "Users"}, "my_ads": {"Mes annonces", "My listings"}, "create": {"Créer le compte", "Create account"},
		"stat_my_ads": {"Mes annonces", "My listings"}, "stat_my_deposits": {"Mes dépôts en conteneur", "My container drop-offs"},
		"stat_available": {"Objets à récupérer", "Items to collect"}, "stat_collected": {"Objets récupérés", "Items collected"},
		"stat_validated_ads": {"Annonces publiées", "Published listings"}, "stat_users": {"Utilisateurs", "Users"},
		"stat_pending_ads": {"Annonces à valider", "Listings to review"}, "stat_pending_deposits": {"Dépôts à valider", "Drop-offs to review"},
	}
	for k, v := range tr {
		db.Exec("INSERT IGNORE INTO translations VALUES('fr',?,?),('en',?,?)", k, v[0], k, v[1])
	}

	// Tableau de bord : les chiffres dépendent du profil connecté
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var email, role, prenom, nom string
		db.QueryRow("SELECT email,role,IFNULL(prenom,''),IFNULL(nom,'') FROM users WHERE id=?", uid).Scan(&email, &role, &prenom, &nom)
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
		case "professionnel":
			add("stat_available", "SELECT COUNT(*) FROM depots WHERE statut='depose'")
			add("stat_collected", "SELECT COUNT(*) FROM depots WHERE pro_id=?", uid)
		case "salarie":
			add("stat_validated_ads", "SELECT COUNT(*) FROM annonces WHERE statut='validee'")
		case "admin":
			add("stat_users", "SELECT COUNT(*) FROM users")
			add("stat_pending_ads", "SELECT COUNT(*) FROM annonces WHERE statut='en_attente'")
			add("stat_pending_deposits", "SELECT COUNT(*) FROM depots WHERE statut='en_attente'")
		}
		out(w, 200, map[string]any{"email": email, "role": role, "name": strings.TrimSpace(prenom + " " + nom), "stats": stats})
	})

	mux.HandleFunc("GET /api/mes-annonces", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			out(w, 200, rows("SELECT id,titre,type,materiau,ville,prix,statut FROM annonces WHERE user_id=? ORDER BY id DESC", uid))
		}
	})

	// Détail : public si publiée, sinon réservé au propriétaire, à l'admin et aux salariés
	mux.HandleFunc("GET /api/annonces/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		res := rows(`SELECT id,titre,description,type,materiau,ville,prix,statut FROM annonces
			WHERE id=? AND (statut IN ('validee','vendue') OR user_id=? OR ?='admin' OR ?='salarie')`, r.PathValue("id"), uid, role, role)
		if len(res) == 0 {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		out(w, 200, res[0])
	})

	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows("SELECT id,email,role FROM users ORDER BY id"))
		}
	})
	// Création d'un compte avec n'importe quel profil (seul moyen de créer salariés et admins)
	mux.HandleFunc("POST /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		var b struct{ Email, Password, Role string }
		json.NewDecoder(r.Body).Decode(&b)
		switch b.Role {
		case "particulier", "professionnel", "salarie", "admin":
		default:
			out(w, 400, map[string]string{"error": "role"})
			return
		}
		if b.Email == "" || len(b.Password) < 6 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		h, _ := bcrypt.GenerateFromPassword([]byte(b.Password), 10)
		if _, err := db.Exec("INSERT INTO users(email,password,role) VALUES(?,?,?)", b.Email, string(h), b.Role); err != nil {
			out(w, 409, map[string]string{"error": "exists"})
			return
		}
		out(w, 201, map[string]string{"ok": "created"})
	})
}
