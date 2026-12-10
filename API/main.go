package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

var db *sql.DB

func out(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// body décode le JSON de la requête (limité à 1 Mo).
func body(r *http.Request, v any) {
	json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func rows(q string, args ...any) []map[string]any {
	res := []map[string]any{}
	rs, err := db.Query(q, args...)
	if err != nil {
		log.Println(err)
		return res
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	for rs.Next() {
		vals := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range vals {
			ptr[i] = &vals[i]
		}
		rs.Scan(ptr...)
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = vals[i]
			}
		}
		res = append(res, m)
	}
	return res
}

// who renvoie l'utilisateur de la session (jeton valable 30 jours, compte actif).
func who(r *http.Request) (int, string) {
	t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if t == "" {
		return 0, ""
	}
	var id int
	var role string
	if db.QueryRow(`SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token=? AND u.actif=1 AND s.created > NOW() - INTERVAL 30 DAY`, t).Scan(&id, &role) != nil {
		return 0, ""
	}
	return id, role
}

var materiaux = map[string]bool{"bois": true, "metal": true, "plastique": true, "tissu": true, "verre": true, "carton": true, "autre": true}
var etats = map[string]bool{"neuf": true, "bon": true, "reparer": true}

func main() {
	var err error
	cfg := loadConfig()
	appCfg = cfg
	db, err = sql.Open("mysql", cfg.DSN())
	if err != nil {
		log.Fatal(err)
	}
	for i := 0; i < 30 && db.Ping() != nil; i++ {
		time.Sleep(2 * time.Second)
	}
	migrate()
	seedTranslations()

	var n int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE role='admin'").Scan(&n)
	if n == 0 { // compte admin de démo
		h, _ := bcrypt.GenerateFromPassword([]byte("admin123"), 10)
		db.Exec("INSERT INTO users(email,password,role) VALUES('admin@upcycle.test',?,'admin')", string(h))
	}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/register", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Email, Password, Role, Prenom, Nom string }
		body(r, &b)
		if b.Role != "professionnel" {
			b.Role = "particulier"
		}
		b.Email = strings.TrimSpace(strings.ToLower(b.Email))
		if !strings.Contains(b.Email, "@") || len(b.Password) < 6 {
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

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Email, Password string }
		body(r, &b)
		var id int
		var h, role string
		if db.QueryRow("SELECT id,password,role FROM users WHERE email=? AND actif=1", strings.TrimSpace(strings.ToLower(b.Email))).Scan(&id, &h, &role) != nil ||
			bcrypt.CompareHashAndPassword([]byte(h), []byte(b.Password)) != nil {
			out(w, 401, map[string]string{"error": "bad credentials"})
			return
		}
		raw := make([]byte, 32)
		rand.Read(raw)
		t := hex.EncodeToString(raw)
		db.Exec("INSERT INTO sessions(token,user_id) VALUES(?,?)", t, id)
		db.Exec("DELETE FROM sessions WHERE created < NOW() - INTERVAL 30 DAY")
		out(w, 200, map[string]any{"token": t, "role": role, "id": id})
	})

	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		db.Exec("DELETE FROM sessions WHERE token=?", strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		out(w, 200, map[string]string{"ok": "bye"})
	})

	// Recherche d'annonces avec filtres (matériau, ville, type, état, projet potentiel, mot-clé)
	mux.HandleFunc("GET /api/annonces", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		where, args := "statut='validee'", []any{}
		like := func(col, v string) {
			if v != "" {
				where += " AND " + col + " LIKE ?"
				args = append(args, "%"+v+"%")
			}
		}
		like("materiau", q.Get("materiau"))
		like("ville", q.Get("ville"))
		like("projet_potentiel", q.Get("projet"))
		if v := q.Get("type"); v == "don" || v == "vente" {
			where += " AND type=?"
			args = append(args, v)
		}
		if v := q.Get("etat"); etats[v] {
			where += " AND etat=?"
			args = append(args, v)
		}
		if v := q.Get("q"); v != "" {
			where += " AND (titre LIKE ? OR description LIKE ?)"
			args = append(args, "%"+v+"%", "%"+v+"%")
		}
		out(w, 200, rows("SELECT id,titre,description,type,materiau,ville,prix,IFNULL(etat,'') etat,IFNULL(projet_potentiel,'') projet_potentiel,created FROM annonces WHERE "+
			where+" ORDER BY id DESC LIMIT 200", args...))
	})

	mux.HandleFunc("POST /api/annonces", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 {
			out(w, 401, map[string]string{"error": "auth"})
			return
		}
		if role != "particulier" {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		var b struct {
			Titre, Description, Type, Materiau, Ville, Etat, Projet string
			Prix                                                    float64
		}
		body(r, &b)
		b.Titre = strings.TrimSpace(b.Titre)
		if b.Titre == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		if b.Type != "vente" || b.Prix < 0 {
			b.Type, b.Prix = "don", 0
		}
		if !materiaux[b.Materiau] {
			b.Materiau = "autre"
		}
		if !etats[b.Etat] {
			b.Etat = "bon"
		}
		db.Exec("INSERT INTO annonces(user_id,titre,description,type,materiau,ville,prix,etat,projet_potentiel) VALUES(?,?,?,?,?,?,?,?,?)",
			uid, b.Titre, b.Description, b.Type, b.Materiau, strings.TrimSpace(b.Ville), b.Prix, b.Etat, strings.TrimSpace(b.Projet))
		notifyRole("admin", "Annonce à valider", "Nouvelle annonce : "+b.Titre)
		out(w, 201, map[string]string{"ok": "pending validation"})
	})

	mux.HandleFunc("GET /api/admin/annonces", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT a.id,a.titre,a.description,a.type,a.materiau,a.ville,a.prix,a.statut,u.email FROM annonces a LEFT JOIN users u ON u.id=a.user_id
				WHERE a.statut='en_attente' ORDER BY a.id`))
		}
	})
	// Inventaire complet (tous statuts) pour l'administration
	mux.HandleFunc("GET /api/admin/annonces/toutes", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT a.id,a.titre,a.type,a.materiau,a.ville,a.prix,a.statut,u.email FROM annonces a LEFT JOIN users u ON u.id=a.user_id ORDER BY a.id DESC LIMIT 300`))
		}
	})

	mux.HandleFunc("POST /api/admin/annonces/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		st := map[string]string{"valider": "validee", "refuser": "refusee"}[r.PathValue("action")]
		if st == "" {
			out(w, 400, map[string]string{"error": "action"})
			return
		}
		res, _ := db.Exec("UPDATE annonces SET statut=? WHERE id=? AND statut='en_attente'", st, r.PathValue("id"))
		if c, _ := res.RowsAffected(); c > 0 {
			var owner int
			var titre string
			db.QueryRow("SELECT IFNULL(user_id,0),titre FROM annonces WHERE id=?", r.PathValue("id")).Scan(&owner, &titre)
			if st == "validee" {
				notify(owner, "Annonce publiée", "Votre annonce « "+titre+" » est en ligne.")
			} else {
				notify(owner, "Annonce refusée", "Votre annonce « "+titre+" » n'a pas été validée.")
			}
		}
		out(w, 200, map[string]string{"ok": st})
	})

	// i18n : traductions en base ; la langue demandée complète le français (aucune clé manquante)
	mux.HandleFunc("GET /api/langues", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, rows("SELECT DISTINCT lang FROM translations ORDER BY lang"))
	})
	mux.HandleFunc("GET /api/translations/{lang}", func(w http.ResponseWriter, r *http.Request) {
		m := map[string]string{}
		for _, l := range []string{"fr", r.PathValue("lang")} {
			for _, x := range rows("SELECT k,v FROM translations WHERE lang=?", l) {
				k, _ := x["k"].(string)
				v, _ := x["v"].(string)
				m[k] = v
			}
		}
		out(w, 200, m)
	})

	registerContainers(mux)
	registerStripe(mux, cfg)
	registerProfile(mux, cfg)
	registerCatalogue(mux)
	registerAccount(mux, cfg)
	registerInvoices(mux, cfg)
	registerCommunity(mux)
	registerNotifications(mux)
	registerAdmin(mux)

	log.Println("API sur :" + cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
