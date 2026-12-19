#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
docker compose ps
curl --fail --silent http://127.0.0.1:8081/api/status
printf '\n'
