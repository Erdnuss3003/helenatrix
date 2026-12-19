#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
"$(dirname "$0")/backup.sh"
docker compose build --pull database server web
docker compose up -d --no-build --remove-orphans
docker compose ps
