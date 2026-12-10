package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"
)

// notify enregistre une notification dans l'application et tente l'envoi push (OneSignal) si configuré.
func notify(uid int, titre, msg string) {
	if uid == 0 {
		return
	}
	db.Exec("INSERT INTO notifications(user_id,titre,message) VALUES(?,?,?)", uid, titre, msg)
	go pushOneSignal([]int{uid}, titre, msg)
}

// notifyRole envoie une notification à tous les comptes actifs d'un rôle.
func notifyRole(role, titre, msg string) int {
	ids := []int{}
	for _, r := range rows("SELECT id FROM users WHERE role=? AND actif=1", role) {
		ids = append(ids, intv(r["id"]))
	}
	for _, id := range ids {
		db.Exec("INSERT INTO notifications(user_id,titre,message) VALUES(?,?,?)", id, titre, msg)
	}
	if len(ids) > 0 {
		go pushOneSignal(ids, titre, msg)
	}
	return len(ids)
}

// pushOneSignal : notification push via l'API OneSignal (les utilisateurs sont identifiés par leur id via OneSignal.login côté navigateur).
func pushOneSignal(ids []int, titre, msg string) {
	if appCfg.OneSignal.AppID == "" || appCfg.OneSignal.APIKey == "" {
		return
	}
	ext := make([]string, 0, len(ids))
	for _, id := range ids {
		ext = append(ext, strconv.Itoa(id))
	}
	body, _ := json.Marshal(map[string]any{
		"app_id":          appCfg.OneSignal.AppID,
		"target_channel":  "push",
		"include_aliases": map[string]any{"external_id": ext},
		"headings":        map[string]string{"en": titre, "fr": titre},
		"contents":        map[string]string{"en": msg, "fr": msg},
	})
	req, _ := http.NewRequest("POST", "https://api.onesignal.com/notifications?c=push", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Key "+appCfg.OneSignal.APIKey)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		log.Println("onesignal:", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Println("onesignal: HTTP", resp.StatusCode)
	}
}

func registerNotifications(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			out(w, 200, rows("SELECT id,titre,message,lue,created FROM notifications WHERE user_id=? ORDER BY id DESC LIMIT 100", uid))
		}
	})
	mux.HandleFunc("POST /api/notifications/lues", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			db.Exec("UPDATE notifications SET lue=1 WHERE user_id=?", uid)
			out(w, 200, map[string]string{"ok": "read"})
		}
	})
	// Le site PHP lit l'identifiant d'application pour initialiser le SDK push (vide si OneSignal n'est pas configuré)
	mux.HandleFunc("GET /api/push/config", func(w http.ResponseWriter, r *http.Request) {
		out(w, 200, map[string]string{"app_id": appCfg.OneSignal.AppID})
	})
}
