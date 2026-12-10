package main

import (
	"math"
	"net/http"
	"strings"
)

// Coefficients (kg de CO2e évités par kg de matériau réutilisé) : estimation simple, documentée dans le README.
var co2coef = map[string]float64{"bois": 1.5, "metal": 4, "plastique": 2.5, "tissu": 3, "verre": 0.9, "carton": 1.1}

func co2for(mat string, kg float64) float64 {
	c, ok := co2coef[mat]
	if !ok {
		c = 1.5
	}
	return math.Round(kg*c*100) / 100
}

func ownsProject(r *http.Request, uid int) bool {
	var n int
	db.QueryRow("SELECT COUNT(*) FROM projets WHERE id=? AND user_id=?", r.PathValue("id"), uid).Scan(&n)
	return n > 0
}

func registerCommunity(mux *http.ServeMux) {
	// ---------- Projets d'upcycling (particuliers et professionnels)
	mux.HandleFunc("GET /api/projets/mine", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r, "particulier", "professionnel"); uid != 0 {
			out(w, 200, rows(`SELECT id,titre,description,materiau,statut,public,mis_en_avant,dechets_evites_kg,ressources_economisees,
				(SELECT COUNT(*) FROM projet_etapes e WHERE e.projet_id=p.id) etapes FROM projets p WHERE user_id=? ORDER BY id DESC`, uid))
		}
	})
	mux.HandleFunc("POST /api/projets", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Titre, Description, Materiau string }
		body(r, &b)
		b.Titre = strings.TrimSpace(b.Titre)
		if b.Titre == "" || !materiaux[b.Materiau] {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		res, _ := db.Exec("INSERT INTO projets(user_id,titre,description,materiau) VALUES(?,?,?,?)", uid, b.Titre, b.Description, b.Materiau)
		id, _ := res.LastInsertId()
		out(w, 201, map[string]any{"ok": "created", "id": id})
	})
	// Détail : propriétaire, ou tout le monde si le projet est partagé
	mux.HandleFunc("GET /api/projets/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 {
			out(w, 401, map[string]string{"error": "auth"})
			return
		}
		res := rows(`SELECT p.id,p.titre,p.description,p.materiau,p.statut,p.public,p.mis_en_avant,p.dechets_evites_kg,p.ressources_economisees,p.user_id,
			IFNULL(u.prenom,'') prenom FROM projets p JOIN users u ON u.id=p.user_id WHERE p.id=? AND (p.user_id=? OR p.public=1 OR ?='admin')`, r.PathValue("id"), uid, role)
		if len(res) == 0 {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		p := res[0]
		p["mine"] = intv(p["user_id"]) == uid
		delete(p, "user_id")
		p["etapes_list"] = rows("SELECT id,ordre,titre,contenu FROM projet_etapes WHERE projet_id=? ORDER BY ordre,id", r.PathValue("id"))
		p["objets"] = rows(`SELECT a.id,a.titre,a.materiau FROM projet_objets po JOIN annonces a ON a.id=po.annonce_id WHERE po.projet_id=?`, r.PathValue("id"))
		out(w, 200, p)
	})
	mux.HandleFunc("PUT /api/projets/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Titre, Description, Materiau string }
		body(r, &b)
		if strings.TrimSpace(b.Titre) == "" || !materiaux[b.Materiau] {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE projets SET titre=?,description=?,materiau=? WHERE id=? AND user_id=? AND statut='en_cours'", b.Titre, b.Description, b.Materiau, r.PathValue("id"), uid)
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("DELETE /api/projets/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 || !ownsProject(r, uid) {
			if uid != 0 {
				out(w, 404, map[string]string{"error": "not found"})
			}
			return
		}
		db.Exec("DELETE FROM projet_etapes WHERE projet_id=?", r.PathValue("id"))
		db.Exec("DELETE FROM projet_objets WHERE projet_id=?", r.PathValue("id"))
		db.Exec("DELETE FROM projets WHERE id=?", r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "deleted"})
	})
	mux.HandleFunc("POST /api/projets/{id}/etapes", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Titre, Contenu string }
		body(r, &b)
		if !ownsProject(r, uid) || strings.TrimSpace(b.Titre) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO projet_etapes(projet_id,ordre,titre,contenu) VALUES(?,(SELECT IFNULL(MAX(o.ordre),0)+1 FROM (SELECT ordre FROM projet_etapes WHERE projet_id=?) o),?,?)",
			r.PathValue("id"), r.PathValue("id"), b.Titre, b.Contenu)
		out(w, 201, map[string]string{"ok": "added"})
	})
	mux.HandleFunc("DELETE /api/projets/{id}/etapes/{eid}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 || !ownsProject(r, uid) {
			return
		}
		db.Exec("DELETE FROM projet_etapes WHERE id=? AND projet_id=?", r.PathValue("eid"), r.PathValue("id"))
		out(w, 200, map[string]string{"ok": "deleted"})
	})
	// Lier un objet (annonce publiée) au projet
	mux.HandleFunc("POST /api/projets/{id}/objets", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Annonce_id int }
		body(r, &b)
		var n int
		db.QueryRow("SELECT COUNT(*) FROM annonces WHERE id=? AND statut IN ('validee','vendue')", b.Annonce_id).Scan(&n)
		if !ownsProject(r, uid) || n == 0 {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT IGNORE INTO projet_objets(projet_id,annonce_id) VALUES(?,?)", r.PathValue("id"), b.Annonce_id)
		out(w, 201, map[string]string{"ok": "linked"})
	})
	mux.HandleFunc("DELETE /api/projets/{id}/objets/{aid}", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 || !ownsProject(r, uid) {
			return
		}
		db.Exec("DELETE FROM projet_objets WHERE projet_id=? AND annonce_id=?", r.PathValue("id"), r.PathValue("aid"))
		out(w, 200, map[string]string{"ok": "unlinked"})
	})
	// Terminer : saisie des déchets évités (kg) ; le CO2e est calculé selon le matériau
	mux.HandleFunc("POST /api/projets/{id}/terminer", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Kg float64 }
		body(r, &b)
		var mat string
		if b.Kg <= 0 || b.Kg > 100000 || db.QueryRow("SELECT IFNULL(materiau,'autre') FROM projets WHERE id=? AND user_id=? AND statut='en_cours'", r.PathValue("id"), uid).Scan(&mat) != nil {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE projets SET statut='termine',dechets_evites_kg=?,ressources_economisees=? WHERE id=?", b.Kg, co2for(mat, b.Kg), r.PathValue("id"))
		notify(uid, "Projet terminé", "Bravo ! Votre Upcycling Score vient d'augmenter.")
		out(w, 200, map[string]string{"ok": "finished"})
	})
	mux.HandleFunc("POST /api/projets/{id}/partager", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		var b struct{ Public bool }
		body(r, &b)
		db.Exec("UPDATE projets SET public=? WHERE id=? AND user_id=?", b.Public, r.PathValue("id"), uid)
		out(w, 200, map[string]string{"ok": "saved"})
	})
	// Projets partagés par la communauté (les mis en avant d'abord)
	mux.HandleFunc("GET /api/communaute", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r) != 0 {
			out(w, 200, rows(`SELECT p.id,p.titre,p.description,p.materiau,p.statut,p.mis_en_avant,p.dechets_evites_kg,IFNULL(u.prenom,'') prenom
				FROM projets p JOIN users u ON u.id=p.user_id WHERE p.public=1 ORDER BY p.mis_en_avant DESC,p.id DESC LIMIT 100`))
		}
	})
	mux.HandleFunc("POST /api/admin/projets/{id}/avant", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "admin") != 0 {
			db.Exec("UPDATE projets SET mis_en_avant=1-mis_en_avant WHERE id=? AND public=1", r.PathValue("id"))
			out(w, 200, map[string]string{"ok": "toggled"})
		}
	})

	// ---------- Upcycling Score : points = kg évités x 10 + CO2e évité x 2
	mux.HandleFunc("GET /api/score", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "particulier", "professionnel")
		if uid == 0 {
			return
		}
		parMat := rows(`SELECT IFNULL(materiau,'autre') materiau,COUNT(*) projets,SUM(dechets_evites_kg) kg,SUM(ressources_economisees) co2
			FROM projets WHERE user_id=? AND statut='termine' GROUP BY materiau`, uid)
		var kg, co2 float64
		for _, m := range parMat {
			kg += floatv(m["kg"])
			co2 += floatv(m["co2"])
		}
		score := int(kg*10 + co2*2)
		niveau := "debutant"
		if score >= 1000 {
			niveau = "expert"
		} else if score >= 300 {
			niveau = "confirme"
		} else if score >= 50 {
			niveau = "actif"
		}
		out(w, 200, map[string]any{"score": score, "kg": kg, "co2": co2, "niveau": niveau, "par_materiau": parMat})
	})

	// ---------- Tutoriel de première connexion
	mux.HandleFunc("POST /api/tutoriel", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			db.Exec("UPDATE users SET tutoriel_vu=1 WHERE id=?", uid)
			out(w, 200, map[string]string{"ok": "seen"})
		}
	})
	mux.HandleFunc("POST /api/tutoriel/reinit", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			db.Exec("UPDATE users SET tutoriel_vu=0 WHERE id=?", uid)
			out(w, 200, map[string]string{"ok": "reset"})
		}
	})

	// ---------- Conseils et news (rédigés par les salariés, lisibles par tous les comptes connectés)
	mux.HandleFunc("GET /api/contenus", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r) == 0 {
			return
		}
		t := r.URL.Query().Get("type")
		if t != "conseil" && t != "news" {
			t = "conseil"
		}
		out(w, 200, rows(`SELECT c.id,c.titre,c.corps,c.created,c.auteur_id,IFNULL(u.prenom,'') auteur FROM contenus c LEFT JOIN users u ON u.id=c.auteur_id
			WHERE c.type=? AND c.publie=1 ORDER BY c.id DESC LIMIT 100`, t))
	})
	mux.HandleFunc("POST /api/contenus", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r, "salarie", "admin")
		if uid == 0 {
			return
		}
		var b struct{ Type, Titre, Corps string }
		body(r, &b)
		if (b.Type != "conseil" && b.Type != "news") || strings.TrimSpace(b.Titre) == "" || strings.TrimSpace(b.Corps) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO contenus(auteur_id,type,titre,corps,publie) VALUES(?,?,?,?,1)", uid, b.Type, b.Titre, b.Corps)
		if b.Type == "news" {
			notifyRole("particulier", "Nouvelle actualité", b.Titre)
			notifyRole("professionnel", "Nouvelle actualité", b.Titre)
		}
		out(w, 201, map[string]string{"ok": "published"})
	})
	mux.HandleFunc("PUT /api/contenus/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 || (role != "salarie" && role != "admin") {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		var b struct{ Titre, Corps string }
		body(r, &b)
		if strings.TrimSpace(b.Titre) == "" || strings.TrimSpace(b.Corps) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("UPDATE contenus SET titre=?,corps=? WHERE id=? AND (auteur_id=? OR ?='admin')", b.Titre, b.Corps, r.PathValue("id"), uid, role)
		out(w, 200, map[string]string{"ok": "saved"})
	})
	mux.HandleFunc("DELETE /api/contenus/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 || (role != "salarie" && role != "admin") {
			out(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		db.Exec("DELETE FROM contenus WHERE id=? AND (auteur_id=? OR ?='admin')", r.PathValue("id"), uid, role)
		out(w, 200, map[string]string{"ok": "deleted"})
	})

	// ---------- Forum (tous les comptes ; modération par salariés et admin)
	mux.HandleFunc("GET /api/forum", func(w http.ResponseWriter, r *http.Request) {
		if _, role := who(r); role != "" {
			staff := role == "salarie" || role == "admin"
			out(w, 200, rows(`SELECT s.id,s.titre,s.cache,s.created,IFNULL(u.prenom,'') auteur,
				(SELECT COUNT(*) FROM forum_messages m WHERE m.sujet_id=s.id AND m.modere=0) messages
				FROM forum_sujets s JOIN users u ON u.id=s.user_id WHERE (s.cache=0 OR ?) ORDER BY s.id DESC LIMIT 100`, staff))
		} else {
			out(w, 401, map[string]string{"error": "auth"})
		}
	})
	mux.HandleFunc("POST /api/forum", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var b struct{ Titre, Message string }
		body(r, &b)
		if strings.TrimSpace(b.Titre) == "" || strings.TrimSpace(b.Message) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		res, _ := db.Exec("INSERT INTO forum_sujets(user_id,titre) VALUES(?,?)", uid, b.Titre)
		id, _ := res.LastInsertId()
		db.Exec("INSERT INTO forum_messages(sujet_id,user_id,contenu) VALUES(?,?,?)", id, uid, b.Message)
		out(w, 201, map[string]any{"ok": "created", "id": id})
	})
	mux.HandleFunc("GET /api/forum/{id}", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		if uid == 0 {
			out(w, 401, map[string]string{"error": "auth"})
			return
		}
		staff := role == "salarie" || role == "admin"
		sujet := rows("SELECT id,titre,cache FROM forum_sujets WHERE id=? AND (cache=0 OR ?)", r.PathValue("id"), staff)
		if len(sujet) == 0 {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		msgs := rows(`SELECT m.id,IF(m.modere=1 AND NOT ?,'',m.contenu) contenu,m.modere,m.created,IFNULL(u.prenom,'') auteur,u.role,(m.user_id=?) mine
			FROM forum_messages m JOIN users u ON u.id=m.user_id WHERE m.sujet_id=? ORDER BY m.id`, staff, uid, r.PathValue("id"))
		sujet[0]["messages"] = msgs
		out(w, 200, sujet[0])
	})
	mux.HandleFunc("POST /api/forum/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		uid := need(w, r)
		if uid == 0 {
			return
		}
		var b struct{ Contenu string }
		body(r, &b)
		var n int
		db.QueryRow("SELECT COUNT(*) FROM forum_sujets WHERE id=? AND cache=0", r.PathValue("id")).Scan(&n)
		if n == 0 || strings.TrimSpace(b.Contenu) == "" {
			out(w, 400, map[string]string{"error": "invalid"})
			return
		}
		db.Exec("INSERT INTO forum_messages(sujet_id,user_id,contenu) VALUES(?,?,?)", r.PathValue("id"), uid, b.Contenu)
		out(w, 201, map[string]string{"ok": "posted"})
	})
	// Modération : masquer / rétablir un message, cacher un sujet entier
	mux.HandleFunc("POST /api/forum/messages/{mid}/masquer", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "salarie", "admin") != 0 {
			db.Exec("UPDATE forum_messages SET modere=1-modere WHERE id=?", r.PathValue("mid"))
			out(w, 200, map[string]string{"ok": "toggled"})
		}
	})
	mux.HandleFunc("POST /api/forum/{id}/cacher", func(w http.ResponseWriter, r *http.Request) {
		if need(w, r, "salarie", "admin") != 0 {
			db.Exec("UPDATE forum_sujets SET cache=1-cache WHERE id=?", r.PathValue("id"))
			out(w, 200, map[string]string{"ok": "toggled"})
		}
	})
}
