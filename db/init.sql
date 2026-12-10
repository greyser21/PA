SET NAMES utf8mb4;
CREATE TABLE users(id INT AUTO_INCREMENT PRIMARY KEY, email VARCHAR(190) UNIQUE, password VARCHAR(100), role ENUM('particulier','professionnel','salarie','admin') DEFAULT 'particulier', tutoriel_vu TINYINT(1) DEFAULT 0, stripe_customer_id VARCHAR(40) NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB;
CREATE TABLE sessions(token CHAR(64) PRIMARY KEY, user_id INT, created DATETIME DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE annonces(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, titre VARCHAR(150), description TEXT, type ENUM('don','vente') DEFAULT 'don', materiau VARCHAR(60), ville VARCHAR(80), prix DECIMAL(8,2) DEFAULT 0, statut ENUM('en_attente','validee','refusee','vendue') DEFAULT 'en_attente', created DATETIME DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE translations(lang VARCHAR(5), k VARCHAR(60), v VARCHAR(255), PRIMARY KEY(lang,k));
INSERT INTO translations VALUES
('fr','ads','Annonces'),('fr','post','Déposer une annonce'),('fr','login','Connexion'),('fr','register','Inscription'),('fr','logout','Déconnexion'),('fr','admin','Back-office'),('fr','title','Titre'),('fr','desc','Description'),('fr','material','Matériau'),('fr','city','Ville'),('fr','price','Prix (€)'),('fr','donation','Don'),('fr','sale','Vente'),('fr','submit','Envoyer'),('fr','search','Rechercher'),('fr','validate','Valider'),('fr','reject','Refuser'),('fr','pending','Annonces en attente'),('fr','password','Mot de passe'),('fr','pending_msg','Votre annonce sera publiée après validation.'),
('en','ads','Listings'),('en','post','Post a listing'),('en','login','Log in'),('en','register','Sign up'),('en','logout','Log out'),('en','admin','Back-office'),('en','title','Title'),('en','desc','Description'),('en','material','Material'),('en','city','City'),('en','price','Price (€)'),('en','donation','Donation'),('en','sale','Sale'),('en','submit','Submit'),('en','search','Search'),('en','validate','Approve'),('en','reject','Reject'),('en','pending','Pending listings'),('en','password','Password'),('en','pending_msg','Your listing will be published after review.');

-- ===== Conteneurs et dépôts =====
CREATE TABLE IF NOT EXISTS conteneurs(id INT AUTO_INCREMENT PRIMARY KEY, nom VARCHAR(80), adresse VARCHAR(150));
CREATE TABLE IF NOT EXISTS depots(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT, conteneur_id INT, objet VARCHAR(150), description TEXT,
  statut ENUM('en_attente','valide','refuse','depose','recupere') DEFAULT 'en_attente', code_ouverture CHAR(6), code_barre VARCHAR(20) UNIQUE, pro_id INT NULL,
  created DATETIME DEFAULT CURRENT_TIMESTAMP);

-- ===== Projets d'Upcycling et Upcycling Score =====
CREATE TABLE projets(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150) NOT NULL, description TEXT,
  statut ENUM('en_cours','termine') DEFAULT 'en_cours', public TINYINT(1) DEFAULT 0, mis_en_avant TINYINT(1) DEFAULT 0,
  dechets_evites_kg DECIMAL(8,2) DEFAULT 0, ressources_economisees DECIMAL(8,2) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE projet_etapes(id INT AUTO_INCREMENT PRIMARY KEY, projet_id INT NOT NULL, ordre INT, titre VARCHAR(150), contenu TEXT,
  FOREIGN KEY(projet_id) REFERENCES projets(id) ON DELETE CASCADE) ENGINE=InnoDB;
CREATE TABLE projet_objets(projet_id INT, annonce_id INT, PRIMARY KEY(projet_id,annonce_id),
  FOREIGN KEY(projet_id) REFERENCES projets(id) ON DELETE CASCADE, FOREIGN KEY(annonce_id) REFERENCES annonces(id)) ENGINE=InnoDB;

-- ===== Catalogue : formations, ateliers, événements, planning =====
CREATE TABLE activites(id INT AUTO_INCREMENT PRIMARY KEY, animateur_id INT, type ENUM('formation','atelier','evenement') NOT NULL,
  titre VARCHAR(150), description TEXT, prix DECIMAL(8,2) DEFAULT 0, places INT DEFAULT 0, debut DATETIME, fin DATETIME, lieu VARCHAR(150),
  statut ENUM('brouillon','en_attente','validee','refusee') DEFAULT 'brouillon', FOREIGN KEY(animateur_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE inscriptions(user_id INT, activite_id INT, paye TINYINT(1) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY(user_id,activite_id), FOREIGN KEY(user_id) REFERENCES users(id), FOREIGN KEY(activite_id) REFERENCES activites(id)) ENGINE=InnoDB;

-- ===== Finance : abonnements, contrats, transactions (Stripe), documents PDF =====
CREATE TABLE abonnements(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, formule VARCHAR(40), prix_mensuel DECIMAL(8,2),
  debut DATE, fin DATE NULL, stripe_subscription_id VARCHAR(80), statut ENUM('actif','resilie','impaye') DEFAULT 'actif', FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE contrats(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('abonnement','publicite','partenariat'), montant DECIMAL(8,2),
  debut DATE, fin DATE, statut ENUM('brouillon','actif','termine') DEFAULT 'brouillon', FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE transactions(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('achat_objet','abonnement','formation','publicite'),
  reference_id INT NULL, montant DECIMAL(8,2), taux_commission DECIMAL(4,2) DEFAULT 0, commission DECIMAL(8,2) DEFAULT 0,
  stripe_payment_id VARCHAR(80), stripe_session_id VARCHAR(80), devise CHAR(3) DEFAULT 'eur', statut ENUM('en_attente','paye','rembourse','echoue') DEFAULT 'en_attente', created DATETIME DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE documents(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, type ENUM('facture','contrat','bordereau','attestation'),
  nom VARCHAR(150), chemin VARCHAR(255), transaction_id INT NULL, created DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;

-- ===== Notifications, communauté, contenus =====
CREATE TABLE notifications(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150), message TEXT, lue TINYINT(1) DEFAULT 0,
  created DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE forum_sujets(id INT AUTO_INCREMENT PRIMARY KEY, user_id INT NOT NULL, titre VARCHAR(150), cache TINYINT(1) DEFAULT 0,
  created DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE forum_messages(id INT AUTO_INCREMENT PRIMARY KEY, sujet_id INT NOT NULL, user_id INT NOT NULL, contenu TEXT, modere TINYINT(1) DEFAULT 0,
  created DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(sujet_id) REFERENCES forum_sujets(id) ON DELETE CASCADE, FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB;
CREATE TABLE contenus(id INT AUTO_INCREMENT PRIMARY KEY, auteur_id INT, type ENUM('conseil','news'), titre VARCHAR(150), corps TEXT,
  publie TINYINT(1) DEFAULT 0, created DATETIME DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(auteur_id) REFERENCES users(id)) ENGINE=InnoDB;

-- ===== Idempotence des webhooks Stripe =====
CREATE TABLE stripe_events(id VARCHAR(80) PRIMARY KEY, type VARCHAR(80), created DATETIME DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB;
