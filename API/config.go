package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

type Config struct {
	Port string `json:"port"`
	DB   struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
		Name     string `json:"name"`
	} `json:"db"`
	Stripe struct {
		SecretKey     string  `json:"secret_key"`
		WebhookSecret string  `json:"webhook_secret"`
		BaseURL       string  `json:"base_url"`
		CommissionPct float64 `json:"commission_pct"`
		PremiumEUR    float64 `json:"premium_eur"`
	} `json:"stripe"`
	Seed []struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
		Prenom   string `json:"prenom"`
		Nom      string `json:"nom"`
	} `json:"seed"`
	SMTP struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
		From     string `json:"from"`
	} `json:"smtp"`
	OneSignal struct {
		AppID  string `json:"app_id"`
		APIKey string `json:"api_key"`
	} `json:"onesignal"`
	StorageDir string `json:"storage_dir"`
}

// loadConfig lit config.json (ou le fichier indiqué par la variable CONFIG).
func loadConfig() Config {
	path := os.Getenv("CONFIG")
	if path == "" {
		path = "config.json"
	}
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal("config introuvable: ", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Fatal("config invalide: ", err)
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	if c.Stripe.BaseURL == "" {
		c.Stripe.BaseURL = "http://localhost:8000"
	}
	if c.Stripe.CommissionPct <= 0 {
		c.Stripe.CommissionPct = 7 // commission UpcycleConnect : 5 à 10 %
	}
	if c.StorageDir == "" {
		c.StorageDir = "data/documents"
	}
	return c
}

func (c Config) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4", c.DB.User, c.DB.Password, c.DB.Host, c.DB.Port, c.DB.Name)
}
