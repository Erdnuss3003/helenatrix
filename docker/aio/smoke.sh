#!/bin/sh
set -eu
name="htx-smoke-$$"
docker run -d --network none --name "$name" "$1"
trap 'docker logs --tail 12 "$name"; docker rm -fv "$name"' EXIT
ready() {
    for tick in $(seq 1 60); do
        if docker exec "$name" sh /opt/aio/health.sh 2>/dev/null; then return; fi
        sleep 2
    done
    exit 1
}
ready
docker exec "$name" touch /data/storage/before
docker exec "$name" curl -fsSL http://127.0.0.1:8080/login.php | grep -q Ersteinrichtung
docker exec "$name" curl -fsS -H 'Content-Type: application/json' -d '{"action":"create"}' http://127.0.0.1:8081/api/backups/actions
for tick in $(seq 1 45); do
    if docker exec "$name" grep -q success /data/config/backup-operation.json; then break; fi
    sleep 2
done
docker exec "$name" grep -q success /data/config/backup-operation.json
docker exec "$name" env HELENATRIX_AIO=1 sh /opt/scripts/docker/rehearse-latest-backup.sh --backup-dir /data/backups --passphrase-file /data/backup.key
id=$(docker exec "$name" cat /data/config/installation-id)
archive=$(docker exec "$name" sh -c 'basename /data/backups/*.tar.gz.enc')
docker exec "$name" mv /data/storage/before /data/storage/after
docker exec "$name" curl -fsS -H 'Content-Type: application/json' -d "{\"action\":\"restore\",\"name\":\"$archive\"}" http://127.0.0.1:8081/api/backups/actions
for tick in $(seq 1 45); do
    if docker exec "$name" test -f /data/storage/before; then break; fi
    sleep 2
done
docker exec "$name" test -f /data/storage/before
docker exec "$name" test ! -e /data/storage/after
ready
docker exec "$name" grep -q success /data/config/backup-operation.json
docker stop -t 30 "$name"
test "$(docker inspect -f '{{.State.ExitCode}}' "$name")" = 0
docker start "$name"
ready
test "$id" = "$(docker exec "$name" cat /data/config/installation-id)"
