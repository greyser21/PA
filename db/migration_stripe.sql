ALTER TABLE users ADD COLUMN IF NOT EXISTS stripe_customer_id VARCHAR(40) NULL;
ALTER TABLE annonces MODIFY statut ENUM('en_attente','validee','refusee','vendue') DEFAULT 'en_attente';
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS stripe_session_id VARCHAR(80), ADD COLUMN IF NOT EXISTS devise CHAR(3) DEFAULT 'eur';
CREATE TABLE IF NOT EXISTS stripe_events(id VARCHAR(80) PRIMARY KEY, type VARCHAR(80), created DATETIME DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB;
