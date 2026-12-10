#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
cmd="${1:-up}"

case "$cmd" in
  up)
    command -v docker >/dev/null || { echo "Docker n'est pas installé."; exit 1; }
    if [ ! -f API/config.json ]; then
      cp API/config.example.json API/config.json
      echo "API/config.json créé depuis le modèle : renseignez-y mots de passe et clés Stripe, puis relancez."
      exit 1
    fi
    docker compose up --build -d
    echo "Site : http://localhost:8000 | Back-office : http://localhost:8001 | Mails de test : http://localhost:8025"
    ;;
  down)
    docker compose down
    ;;
  backup)
    mkdir -p backups
    f="backups/upcycle-$(date +%Y%m%d-%H%M%S).sql"
    docker compose exec -T db sh -c 'mariadb-dump -uupcycle -p"$MARIADB_PASSWORD" upcycle' > "$f"
    echo "Sauvegarde : $f"
    ;;
  package)
    mkdir -p dist
    out="dist/upcycleconnect-$(date +%Y%m%d).tar.gz"
    tar --exclude='API/config.json' --exclude='.git' --exclude='dist' --exclude='backups' -czf "$out" .
    echo "Archive créée : $out (API/config.json n'est pas inclus : copiez config.example.json sur le serveur)"
    ;;
  *)
    echo "Usage : $0 {up|down|backup|package}"; exit 1
    ;;
esac
