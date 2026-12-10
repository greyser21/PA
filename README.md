# UpcycleConnect

Projet de fin d'année ESGI 2026 — Plateforme d'upcycling intelligent.

## Structure

```
.
├── cmd/server/      # Entry point du serveur Go (http.ListenAndServe)
├── internal/        # Packages Go internes (handlers, models, etc.)
├── web/             # Frontend (HTML, CSS, JS)
│   ├── css/
│   └── js/
└── go.mod
```

## Lancer le serveur

```sh
go run ./cmd/server
```

Puis ouvrir http://localhost:8080

## Stack MariaDB + API Go + site PHP + back-office (Docker)

```sh
cp API/config.example.json API/config.json   # puis renseigner mots de passe (et clés Stripe si disponibles)
docker compose up --build                    # ou ./deploy.sh up
```

| Adresse | Application |
|---|---|
| http://localhost:8000 | Site : particuliers, professionnels, salariés (inscription pour les deux premiers) |
| http://localhost:8001 | Back-office : administrateurs uniquement (application web distincte) |
| http://localhost:8025 | Mailpit : boîte mail de test où arrivent les factures PDF |

**Architecture.** `API/*.go` (API Go + MariaDB) ; `web/` : un seul code PHP lancé en deux modes (`APP_MODE=site` ou `admin`) ; `db/init.sql` : schéma initial. L'API complète le schéma au démarrage (`migrate()`), sans jamais supprimer de données. L'API Gin en mémoire des collègues (`API/cmd`, `API/internal`, `cmd/server`) n'est pas modifiée.

**Comptes.** L'inscription crée un particulier ou un professionnel. Les comptes salarié et administrateur sont créés par un administrateur depuis le back-office (« Utilisateurs »). Au tout premier démarrage, un admin de démo `admin@upcycle.test` / `admin123` est créé s'il n'existe aucun admin : à changer. Le bloc facultatif `seed` de `config.json` crée des comptes au démarrage ; il peut être supprimé une fois les comptes créés.

**Paiements Stripe.** Sans clé `sk_test_...` dans `config.json`, le site fonctionne en *mode démonstration* : l'achat est confirmé immédiatement (facture PDF et e-mail compris). Avec une clé de test : `stripe listen --forward-to localhost:8000/stripe/webhook`, puis renseigner le `whsec_...` affiché. Encaissement simple : UpcycleConnect encaisse tout, prélève `commission_pct` % sur les ventes d'objets ; le reversement aux vendeurs est manuel (affiché dans Finance).

**Documents.** Factures, bordereaux de dépôt et contrats sont générés en PDF, conservés sur le volume `docsdata` (`storage_dir`) et consultables dans « Mes documents ». Les factures sont envoyées par e-mail (bloc `smtp`).

**Notifications.** Dans l'application (cloche) et en push via OneSignal si `onesignal.app_id` / `api_key` sont renseignés.

**Images des annonces.** Déposer `bois.jpg`, `metal.jpg`, `plastique.jpg`, `tissu.jpg`, `verre.jpg`, `carton.jpg`, `autre.jpg` dans `web/img/materiaux/`.

**Langues.** Back-office > Traductions : ajouter une langue ou modifier un texte, sans toucher au code.

**Upcycling Score.** Points = 10 × kg de déchets évités + 2 × kg de CO₂e évité ; CO₂e = kg × coefficient du matériau (bois 1,5 ; métal 4 ; plastique 2,5 ; tissu 3 ; verre 0,9 ; carton 1,1 ; autre 1,5), estimation indicative.

**Réinitialiser les données** : `docker compose down -v` (efface la base). `./deploy.sh backup` sauvegarde la base, `./deploy.sh package` crée une archive déployable sans secrets.

Les pages statiques `web/*.html` des collègues restent accessibles (`/index.html`, `/user.html`...) et fonctionnent avec leur serveur Gin (`go run ./cmd/server`, port 8090).

## Bloc Sciences (module 1) : reporting et IA
Dossier `science/` (Python), service `science` du compose, port **8002** (lien « Reporting & IA » dans le back-office).
- `dataset.py` : génère le dataset (1500 acteurs, 24 prestations, ~2200 inscriptions) dans `science/data/*.csv`.
- `train.py` : compare 3 modèles de classification (prestation demandée par un acteur), garde le meilleur.
- `reporting.py` : dashboards acteurs / prestations / modèle dans `rapport.html`.
- `server.py` : sert le rapport, `POST /api/predict` et le téléchargement des CSV. Au démarrage, `run.py` refait tout.
Sans Docker : `cd science && pip install -r requirements.txt && python run.py`, puis http://localhost:8002.
