package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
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

// newCodes attribue un code d'ouverture et un code-barres uniques (l'index UNIQUE sur code_barre garantit l'unicité).
func newCodes(depotID string) (string, string, bool) {
	for i := 0; i < 8; i++ {
		open, bar := digits(6), "UC"+digits(10)
		if _, err := db.Exec("UPDATE depots SET code_ouverture=?,code_barre=? WHERE id=?", open, bar, depotID); err == nil {
			return open, bar, true
		}
	}
	return "", "", false
}

func registerContainers(mux *http.ServeMux) {
	var n int
	db.QueryRow("SELECT COUNT(*) FROM conteneurs").Scan(&n)
	if n == 0 {
		db.Exec("INSERT INTO conteneurs(nom,adresse) VALUES('Box Paris 10','174 rue La Fayette, Paris 10e'),('Box Montreuil','Entrepôt de Montreuil')")
	}

	mux.HandleFunc("GET /api/conteneurs", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, rows("SELECT id,nom,adresse FROM conteneurs WHERE actif=1 ORDER BY nom"))
	})

	mux.HandleFunc("POST /api/depots", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier")
		if uid == 0 {
			return
		}
		var b struct {
			ConteneurID        int `json:"conteneur_id"`
			Objet, Description string
		}
		body(r, &b)
		var ok int
		db.QueryRow("SELECT COUNT(*) FROM conteneurs WHERE id=? AND actif=1", b.ConteneurID).Scan(&ok)
		if ok == 0 || strings.TrimSpace(b.Objet) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO depots(user_id,conteneur_id,objet,description) VALUES(?,?,?,?)", uid, b.ConteneurID, strings.TrimSpace(b.Objet), b.Description)
		notifyRole("admin", "Dépôt à vérifier", "Nouvelle demande de dépôt : "+b.Objet)
		out(w, 201, map[string]string{"ok": "pending"})
	})

	mux.HandleFunc("GET /api/depots/mine", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "particulier"); uid != 0 {
			out(w, 200, rows(`SELECT d.id,d.objet,d.statut,IFNULL(d.code_ouverture,'') code_ouverture,IFNULL(d.code_barre,'') code_barre,IFNULL(c.nom,'') conteneur
				FROM depots d LEFT JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.user_id=? ORDER BY d.id DESC`, uid))
		}
	})

	mux.HandleFunc("POST /api/depots/{id}/deposer", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier")
		if uid == 0 {
			return
		}
		res, _ := db.Exec("UPDATE depots SET statut='depose' WHERE id=? AND user_id=? AND statut='valide'", r.PathValue("id"), uid)
		if c, _ := res.RowsAffected(); c > 0 {
			var objet, conteneur string
			db.QueryRow("SELECT d.objet,IFNULL(c.nom,'') FROM depots d LEFT JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.id=?", r.PathValue("id")).Scan(&objet, &conteneur)
			notifyRole("professionnel", "Nouvel objet disponible", objet+" est disponible dans le conteneur "+conteneur+".")
		}
		out(w, 200, map[string]string{"ok": "depose"})
	})

	mux.HandleFunc("GET /api/admin/depots", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			out(w, 200, rows(`SELECT d.id,d.objet,d.description,IFNULL(c.nom,'') conteneur,IFNULL(u.email,'') email FROM depots d
				LEFT JOIN conteneurs c ON c.id=d.conteneur_id LEFT JOIN users u ON u.id=d.user_id WHERE d.statut='en_attente' ORDER BY d.id`))
		}
	})

	mux.HandleFunc("POST /api/admin/depots/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") == 0 {
			return
		}
		id := r.PathValue("id")
		var uid, cid int
		var objet string
		if db.QueryRow("SELECT IFNULL(user_id,0),IFNULL(conteneur_id,0),IFNULL(objet,'') FROM depots WHERE id=? AND statut='en_attente'", id).Scan(&uid, &cid, &objet) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		switch r.PathValue("action") {
		case "valider":
			var cap, used int
			var cnom, cadr string
			db.QueryRow("SELECT capacite,nom,IFNULL(adresse,'') FROM conteneurs WHERE id=?", cid).Scan(&cap, &cnom, &cadr)
			db.QueryRow("SELECT COUNT(*) FROM depots WHERE conteneur_id=? AND statut IN ('valide','depose')", cid).Scan(&used)
			if used >= cap {
				out(w, 409, map[string]string{"error": "container full"})
				return
			}
			db.Exec("UPDATE depots SET statut='valide' WHERE id=?", id)
			open, bar, ok := newCodes(id)
			if !ok {
				out(w, 500, map[string]string{"error": "codes"})
				return
			}
			storeDocument(uid, "bordereau", "BD-"+id, []string{"BORDEREAU DE DEPOT BD-" + id, "UpcycleConnect", "",
				"Objet : " + objet, "Conteneur : " + cnom + " - " + cadr, "", "Code d'ouverture : " + open, "Code-barres : " + bar, "",
				"Presentez-vous au conteneur avec ce code d'ouverture. Le code-barres permet au professionnel de recuperer l'objet."}, 0)
			notify(uid, "Dépôt validé", fmt.Sprintf("Votre dépôt « %s » est validé. Code d'ouverture : %s. Code-barres : %s.", objet, open, bar))
		case "refuser":
			db.Exec("UPDATE depots SET statut='refuse' WHERE id=?", id)
			notify(uid, "Dépôt refusé", "Votre demande de dépôt « "+objet+" » n'a pas été acceptée.")
		default:
			out(w, 400, map[string]string{"error": "action"})
			return
		}
		out(w, 200, map[string]string{"ok": "done"})
	})

	mux.HandleFunc("GET /api/depots/disponibles", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "professionnel", "admin") != 0 {
			out(w, 200, rows(`SELECT d.id,d.objet,d.description,IFNULL(c.nom,'') conteneur,IFNULL(c.adresse,'') adresse FROM depots d
				LEFT JOIN conteneurs c ON c.id=d.conteneur_id WHERE d.statut='depose' ORDER BY d.id`))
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
		body(r, &b)
		b.CodeBarre = strings.TrimSpace(b.CodeBarre)
		var owner int
		var objet string
		if db.QueryRow("SELECT IFNULL(user_id,0),IFNULL(objet,'') FROM depots WHERE code_barre=? AND statut='depose'", b.CodeBarre).Scan(&owner, &objet) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		db.Exec("UPDATE depots SET statut='recupere',pro_id=? WHERE code_barre=? AND statut='depose'", uid, b.CodeBarre)
		notify(owner, "Objet récupéré", "Votre objet « "+objet+" » a été récupéré par un professionnel. Merci !")
		out(w, 200, map[string]string{"ok": "recupere"})
	})
}
