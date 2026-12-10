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

func who(r *http.Request) (int, string) {
	t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var id int
	var role string
	if db.QueryRow("SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token=?", t).Scan(&id, &role) != nil {
		return 0, ""
	}
	return id, role
}

func main() {
	var err error
	cfg := loadConfig()
	db, err = sql.Open("mysql", cfg.DSN())
	if err != nil {
		log.Fatal(err)
	}
	for i := 0; i < 30 && db.Ping() != nil; i++ {
		time.Sleep(2 * time.Second)
	}
	var n int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE role='admin'").Scan(&n)
	if n == 0 { // compte admin de démo
		h, _ := bcrypt.GenerateFromPassword([]byte("admin123"), 10)
		db.Exec("INSERT INTO users(email,password,role) VALUES('admin@upcycle.test',?,'admin')", string(h))
	}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/register", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Email, Password, Role string }
		json.NewDecoder(r.Body).Decode(&b)
		if b.Role != "professionnel" {
			b.Role = "particulier"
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

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Email, Password string }
		json.NewDecoder(r.Body).Decode(&b)
		var id int
		var h, role string
		if db.QueryRow("SELECT id,password,role FROM users WHERE email=?", b.Email).Scan(&id, &h, &role) != nil ||
			bcrypt.CompareHashAndPassword([]byte(h), []byte(b.Password)) != nil {
			out(w, 401, map[string]string{"error": "bad credentials"})
			return
		}
		raw := make([]byte, 32)
		rand.Read(raw)
		t := hex.EncodeToString(raw)
		db.Exec("INSERT INTO sessions(token,user_id) VALUES(?,?)", t, id)
		out(w, 200, map[string]any{"token": t, "role": role})
	})

	mux.HandleFunc("GET /api/annonces", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out(w, 200, rows(`SELECT id,titre,description,type,materiau,ville,prix FROM annonces
			WHERE statut='validee' AND (?='' OR materiau LIKE CONCAT('%',?,'%')) AND (?='' OR ville LIKE CONCAT('%',?,'%'))
			ORDER BY id DESC`, q.Get("materiau"), q.Get("materiau"), q.Get("ville"), q.Get("ville")))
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
			Titre, Description, Type, Materiau, Ville string
			Prix                                       float64
		}
		json.NewDecoder(r.Body).Decode(&b)
		if b.Type != "vente" {
			b.Type, b.Prix = "don", 0
		}
		db.Exec("INSERT INTO annonces(user_id,titre,description,type,materiau,ville,prix) VALUES(?,?,?,?,?,?,?)",
			uid, b.Titre, b.Description, b.Type, b.Materiau, b.Ville, b.Prix)
		out(w, 201, map[string]string{"ok": "pending validation"})
	})

	mux.HandleFunc("GET /api/admin/annonces", func(w http.ResponseWriter, r *http.Request) {
		if _, role := who(r); role != "admin" {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		out(w, 200, rows("SELECT id,titre,description,type,materiau,ville,prix FROM annonces WHERE statut='en_attente' ORDER BY id"))
	})

	mux.HandleFunc("POST /api/admin/annonces/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if _, role := who(r); role != "admin" {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		st := map[string]string{"valider": "validee", "refuser": "refusee"}[r.PathValue("action")]
		if st == "" {
			out(w, 400, map[string]string{"error": "action"})
			return
		}
		db.Exec("UPDATE annonces SET statut=? WHERE id=?", st, r.PathValue("id"))
		out(w, 200, map[string]string{"ok": st})
	})

	// i18n : traductions en base, ajout de langue sans toucher au code
	mux.HandleFunc("GET /api/langues", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, rows("SELECT DISTINCT lang FROM translations ORDER BY lang"))
	})
	mux.HandleFunc("GET /api/translations/{lang}", func(w http.ResponseWriter, r *http.Request) {
		m := map[string]string{}
		for _, x := range rows("SELECT k,v FROM translations WHERE lang=?", r.PathValue("lang")) {
			m[x["k"].(string)] = x["v"].(string)
		}
		out(w, 200, m)
	})

	registerContainers(mux)
	registerStripe(mux, cfg)
	registerProfile(mux, cfg)
	registerCatalogue(mux)

	log.Println("API sur :8080")
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
