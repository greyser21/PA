package main

import (
	"log"
	"strconv"
)

// intv / floatv : les valeurs renvoyées par rows() peuvent être int64, float64 ou string selon le protocole MySQL.
func intv(v any) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case int:
		return x
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	case []byte:
		n, _ := strconv.Atoi(string(x))
		return n
	}
	return 0
}

func floatv(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	case []byte:
		f, _ := strconv.ParseFloat(string(x), 64)
		return f
	}
	return 0
}

// migrate crée tout le schéma s'il manque et ajoute les colonnes récentes.
// Idempotent : peut tourner à chaque démarrage, sur une base neuve comme sur une base existante (aucune donnée n'est supprimée).
func migrate() {
	stmts := []string{
		// --- socle
		`CREATE TABLE IF NOT EXISTS users(id INT AUTO_INCREMENT PRIMARY KEY, email VARCHAR(190) UNIQUE, password VARCHAR(100),
			role ENUM('particulier','professionnel','salarie','admin') DEFAULT 'particulier', tutoriel_vu TINYINT(1) DEFAULT 0,
			stripe_customer_id VARCHAR(40) NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS sessions(token CHAR(64) PRIMARY KEY, user_id INT, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS annonces(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, titre VARCHAR(150), description TEXT,
			type ENUM('don','vente') DEFAULT 'don', materiau VARCHAR(60), ville VARCHAR(80), prix DECIMAL(8,2) DEFAULT 0,
			statut ENUM('en_attente','validee','refusee','vendue') DEFAULT 'en_attente', created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS translations(lang VARCHAR(8), k VARCHAR(60), v VARCHAR(500), PRIMARY KEY(lang,k))`,
		// --- conteneurs
		`CREATE TABLE IF NOT EXISTS conteneurs(id INT AUTO_INCREMENT PRIMARY KEY, nom VARCHAR(80), adresse VARCHAR(150))`,
		`CREATE TABLE IF NOT EXISTS depots(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, conteneur_id INT, objet VARCHAR(150), description TEXT,
			statut ENUM('en_attente','valide','refuse','depose','recupere') DEFAULT 'en_attente', code_ouverture CHAR(6), code_barre VARCHAR(20) UNIQUE,
			pro_id INT NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		// --- catalogue
		`CREATE TABLE IF NOT EXISTS activites(id INT AUTO_INCREMENT PRIMARY KEY, animateur_id INT, type ENUM('formation','atelier','evenement','service') NOT NULL,
			titre VARCHAR(150), description TEXT, prix DECIMAL(8,2) DEFAULT 0, places INT DEFAULT 0, debut DATETIME, fin DATETIME, lieu VARCHAR(150),
			statut ENUM('brouillon','en_attente','validee','refusee') DEFAULT 'brouillon')`,
		`CREATE TABLE IF NOT EXISTS inscriptions(user_id INT, activite_id INT, paye TINYINT(1) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(user_id,activite_id))`,
		// --- finance et documents
		`CREATE TABLE IF NOT EXISTS transactions(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('achat_objet','abonnement','formation','publicite'),
			reference_id INT NULL, montant DECIMAL(8,2), taux_commission DECIMAL(4,2) DEFAULT 0, commission DECIMAL(8,2) DEFAULT 0, stripe_payment_id VARCHAR(80),
			stripe_session_id VARCHAR(80), devise CHAR(3) DEFAULT 'eur', statut ENUM('en_attente','paye','rembourse','echoue') DEFAULT 'en_attente',
			created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS stripe_events(id VARCHAR(80) PRIMARY KEY, type VARCHAR(80), created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS contrats(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('abonnement','publicite','partenariat'), montant DECIMAL(8,2),
			debut DATE, fin DATE, statut ENUM('brouillon','actif','termine') DEFAULT 'brouillon')`,
		`CREATE TABLE IF NOT EXISTS documents(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('facture','contrat','bordereau','attestation'),
			nom VARCHAR(150), chemin VARCHAR(255), transaction_id INT NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS charges(id INT AUTO_INCREMENT PRIMARY KEY, libelle VARCHAR(150) NOT NULL, categorie VARCHAR(60), montant DECIMAL(10,2) NOT NULL,
			date_charge DATE NOT NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		// --- communauté
		`CREATE TABLE IF NOT EXISTS notifications(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150), message TEXT, lue TINYINT(1) DEFAULT 0,
			created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS contenus(id INT AUTO_INCREMENT PRIMARY KEY, auteur_id INT, type ENUM('conseil','news'), titre VARCHAR(150), corps TEXT,
			publie TINYINT(1) DEFAULT 1, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS forum_sujets(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150), cache TINYINT(1) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS forum_messages(id INT AUTO_INCREMENT PRIMARY KEY, sujet_id INT NOT NULL, user_id INT NOT NULL, contenu TEXT, modere TINYINT(1) DEFAULT 0,
			created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS projets(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150) NOT NULL, description TEXT,
			statut ENUM('en_cours','termine') DEFAULT 'en_cours', public TINYINT(1) DEFAULT 0, mis_en_avant TINYINT(1) DEFAULT 0, dechets_evites_kg DECIMAL(8,2) DEFAULT 0,
			ressources_economisees DECIMAL(8,2) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS projet_etapes(id INT AUTO_INCREMENT PRIMARY KEY, projet_id INT NOT NULL, ordre INT, titre VARCHAR(150), contenu TEXT)`,
		`CREATE TABLE IF NOT EXISTS projet_objets(projet_id INT, annonce_id INT, PRIMARY KEY(projet_id,annonce_id))`,

		// --- colonnes ajoutées après coup (bases existantes)
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS actif TINYINT(1) NOT NULL DEFAULT 1`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS prenom VARCHAR(60) NULL`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS nom VARCHAR(60) NULL`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS tutoriel_vu TINYINT(1) DEFAULT 0`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS stripe_customer_id VARCHAR(40) NULL`,
		`ALTER TABLE annonces MODIFY statut ENUM('en_attente','validee','refusee','vendue') DEFAULT 'en_attente'`,
		`ALTER TABLE annonces ADD COLUMN IF NOT EXISTS etat VARCHAR(30) NULL`,
		`ALTER TABLE annonces ADD COLUMN IF NOT EXISTS projet_potentiel VARCHAR(150) NULL`,
		`ALTER TABLE activites MODIFY type ENUM('formation','atelier','evenement','service') NOT NULL`,
		`ALTER TABLE projets ADD COLUMN IF NOT EXISTS materiau VARCHAR(40) NULL`,
		`ALTER TABLE contrats ADD COLUMN IF NOT EXISTS titre VARCHAR(150) NULL`,
		`ALTER TABLE contrats ADD COLUMN IF NOT EXISTS paye TINYINT(1) NOT NULL DEFAULT 0`,
		`ALTER TABLE conteneurs ADD COLUMN IF NOT EXISTS capacite INT NOT NULL DEFAULT 20`,
		`ALTER TABLE conteneurs ADD COLUMN IF NOT EXISTS actif TINYINT(1) NOT NULL DEFAULT 1`,
		`ALTER TABLE contenus MODIFY publie TINYINT(1) DEFAULT 1`,
		`ALTER TABLE translations MODIFY v VARCHAR(500)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			head := q
			if len(head) > 70 {
				head = head[:70]
			}
			log.Println("migration:", err, "->", head)
		}
	}
}
