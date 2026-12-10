package main

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
)

func digits(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		d, _ := rand.Int(rand.Reader, big.NewInt(10))
		s += d.String()
	}
	return s
}

// need renvoie l'id de l'utilisateur si connecté et si son rôle est autorisé (sinon écrit l'erreur et renvoie 0)
func need(w http.ResponseWriter, r *http.Request, roles ...string) int {
	uid, role := who(r)
	if uid == 0 {
		out(w, 401, map[string]string{"error": "auth"})
		return 0
	}
	if len(roles) > 0 {
		for _, x := range roles {
			if x == role {
				return uid
			}
		}
		out(w, 403, map[string]string{"error": "forbidden"})
		return 0
	}
	return uid
}

func registerContainers(mux *http.ServeMux) {
	db.Exec(`CREATE TABLE IF NOT EXISTS conteneurs(id INT AUTO_INCREMENT PRIMARY KEY, nom VARCHAR(80), adresse VARCHAR(150))`)
	db.Exec(`CREATE TABLE IF NOT EXISTS depots(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, conteneur_id INT, objet VARCHAR(150), description TEXT,
		statut ENUM('en_attente','valide','refuse','depose','recupere') DEFAULT 'en_attente', code_ouverture CHAR(6), code_barre VARCHAR(20) UNIQUE, pro_id INT NULL,
		created DATETIME DEFAULT CURRENT_TIMESTAMP)`)
	var n int
	db.QueryRow("SELECT COUNT(*) FROM conteneurs").Scan(&n)
	if n == 0 {
		db.Exec("INSERT INTO conteneurs(nom,adresse) VALUES('Box Paris 10','174 rue La Fayette, Paris 10e'),('Box Montreuil','Entrepôt de Montreuil')")
	}
	tr := map[string][2]string{
		"containers": {"Conteneurs", "Containers"}, "object": {"Objet", "Item"}, "request": {"Demander un dépôt", "Request a drop-off"},
		"my_requests": {"Mes demandes", "My requests"}, "open_code": {"Code d'ouverture", "Opening code"}, "barcode": {"Code-barres", "Barcode"},
		"mark_deposited": {"J'ai déposé l'objet", "I dropped the item"}, "retrieve": {"Récupérer", "Pick up"},
		"available": {"Objets disponibles", "Available items"}, "scan": {"Code-barres de l'objet", "Item barcode"},
		"admin_deposits": {"Demandes de dépôt", "Drop-off requests"}, "status": {"Statut", "Status"},
	}
	for k, v := range tr {
		db.Exec("INSERT IGNORE INTO translations VALUES('fr',?,?),('en',?,?)", k, v[0], k, v[1])
	}

	mux.HandleFunc("GET /api/conteneurs", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, rows("SELECT id,nom,adresse FROM conteneurs"))
	})
	mux.HandleFunc("POST /api/depots", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier")
		if uid == 0 {
			return
		}
		var b struct {
			ConteneurID       int `json:"conteneur_id"`
			Objet, Description string
		}
		json.NewDecoder(r.Body).Decode(&b)
		db.Exec("INSERT INTO depots(user_id,conteneur_id,objet,description) VALUES(?,?,?,?)", uid, b.ConteneurID, b.Objet, b.Description)
		out(w, 201, map[string]string{"ok": "pending"})
	})
	mux.HandleFunc("GET /api/depots/mine", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "particulier"); uid != 0 {
			out(w, 200, rows("SELECT id,objet,statut,IFNULL(code_ouverture,'') code_ouverture,IFNULL(code_barre,'') code_barre FROM depots WHERE user_id=? ORDER BY id DESC", uid))
		}
	})
	mux.HandleFunc("POST /api/depots/{id}/deposer", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "particulier"); uid != 0 {
			db.Exec("UPDATE depots SET statut='depose' WHERE id=? AND user_id=? AND statut='valide'", r.PathValue("id"), uid)
			out(w, 200, map[string]string{"ok": "depose"})
		}
	})
	mux.HandleFunc("GET /api/admin/depots", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows("SELECT d.id,d.objet,d.description,c.nom conteneur FROM depots d JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.statut='en_attente' ORDER BY d.id"))
		}
	})
	mux.HandleFunc("POST /api/admin/depots/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		if r.PathValue("action") == "valider" {
			// codes générés à la validation (l'unicité du code-barres est garantie par l'index UNIQUE)
			db.Exec("UPDATE depots SET statut='valide',code_ouverture=?,code_barre=? WHERE id=? AND statut='en_attente'",
				digits(6), "UC"+digits(10), r.PathValue("id"))
		} else {
			db.Exec("UPDATE depots SET statut='refuse' WHERE id=? AND statut='en_attente'", r.PathValue("id"))
		}
		out(w, 200, map[string]string{"ok": "done"})
	})
	mux.HandleFunc("GET /api/depots/disponibles", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "professionnel", "admin") != 0 {
			out(w, 200, rows("SELECT d.id,d.objet,d.description,c.nom conteneur FROM depots d JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.statut='depose' ORDER BY d.id"))
		}
	})
	mux.HandleFunc("POST /api/depots/recuperer", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "professionnel", "admin")
		if uid == 0 {
			return
		}
		var b struct {
			CodeBarre string `json:"code_barre"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		res, _ := db.Exec("UPDATE depots SET statut='recupere',pro_id=? WHERE code_barre=? AND statut='depose'", uid, b.CodeBarre)
		if c, _ := res.RowsAffected(); c == 0 {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		out(w, 200, map[string]string{"ok": "recupere"})
	})
}
