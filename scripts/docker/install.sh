#!/bin/sh
set -eu

cd "$(dirname "$0")/../.."

if [ "$(uname -s)" != "Linux" ]; then
    echo "Helenatrix Docker is currently supported on Linux only." >&2
    exit 1
fi
if ! command -v docker >/dev/null 2>&1 || ! docker compose version >/dev/null 2>&1; then
    echo "Docker Engine with the Compose plugin is required." >&2
    exit 1
fi
if ! command -v curl >/dev/null 2>&1; then
    echo "curl is required for the readiness check." >&2
    exit 1
fi
if [ ! -f .env ]; then
    umask 077
    db_password="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
    root_password="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
    sed -e "s/replace-with-a-long-random-password/$db_password/" \
        -e "s/replace-with-a-different-long-random-password/$root_password/" \
        .env.example > .env
    echo "A protected .env file with random database passwords was created."
fi

docker compose build --pull database server web
docker compose up -d --no-build
echo "Waiting for Helenatrix..."
attempt=0
until curl --fail --silent http://127.0.0.1:8080/login.php >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 60 ]; then
        docker compose ps
        echo "Helenatrix did not become ready in time. Check: docker compose logs" >&2
        exit 1
    fi
    sleep 2
done

host_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
echo "Helenatrix is ready."
echo "Web interface: http://${host_ip:-127.0.0.1}:8080"
echo "TFTP service:  ${host_ip:-127.0.0.1}:69/UDP"
