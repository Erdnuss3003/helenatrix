#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
docker compose down
echo "Containers were removed. Persistent volumes and .env were preserved."
