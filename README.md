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

## Stack MariaDB + API Go (config) + site PHP + Stripe

Lancement avec Docker :

```sh
cp API/config.example.json API/config.json   # puis renseigner mots de passe et clés Stripe
docker compose up --build                    # site sur http://localhost:8000
```

- `API/` : l'API Go de la base MariaDB (`main.go`, `containers.go`, `stripe.go`, `config.go`) cohabite avec l'API Gin en mémoire (`API/cmd`, `API/internal`). Elles utilisent le même `API/go.mod`.
- `API/config.json` : accès à la base et clés Stripe. Non versionné, modèle dans `API/config.example.json`.
- `db/init.sql` : schéma MariaDB (exécuté uniquement à la première création du volume : `docker compose down -v` pour repartir de zéro). `db/migration_stripe.sql` pour une base existante.
- `web/index.php` : site PHP, servi en priorité sur `/` (`DirectoryIndex`). Les pages statiques `web/*.html` restent accessibles (`/index.html`, `/user.html`...) et fonctionnent avec le serveur Gin (`go run ./cmd/server`).
- Les deux API écoutent par défaut sur le port 8080 : ne pas les lancer en même temps sur la même machine.
- Admin de démo : admin@upcycle.test / admin123 (à changer).
- Ajouter une langue : `INSERT INTO translations (lang,k,v) ...` (aucun code à modifier).
