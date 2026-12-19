#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
old_project="tftp-helenatrix"
new_project="helenatrix"

command -v docker >/dev/null 2>&1 || { echo "docker is required" >&2; exit 1; }
cd "$project_dir"

copy_volume() {
    old_volume="${old_project}_helenatrix-$1"
    new_volume="${new_project}_helenatrix-$1"
    docker volume inspect "$old_volume" >/dev/null 2>&1 || return 0
    if docker volume inspect "$new_volume" >/dev/null 2>&1; then
        echo "Target volume already exists: $new_volume" >&2
        exit 1
    fi
    docker volume create "$new_volume" >/dev/null
    docker run --rm -v "$old_volume:/source:ro" -v "$new_volume:/target" alpine:3.24.1 \
        sh -c 'cd /source && tar cf - . | tar xf - -C /target'
    echo "Migrated volume: $new_volume"
}

docker compose -p "$old_project" down
for item in config storage uploads ftp database tls; do
    copy_volume "$item"
done

docker run --rm -v "${new_project}_helenatrix-config:/config" alpine:3.24.1 sh -c '
    if [ -f /config/tftp-helenatrix.json ] && [ ! -f /config/helenatrix.json ]; then
        mv /config/tftp-helenatrix.json /config/helenatrix.json
    fi
'

docker compose -p "$new_project" up -d database
attempt=0
until docker compose -p "$new_project" exec -T database healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 60 ] || { echo "database did not become ready" >&2; exit 1; }
    sleep 2
done

docker compose -p "$new_project" exec -T database sh -c '
    mariadb -uroot -p"$MARIADB_ROOT_PASSWORD" <<SQL
CREATE DATABASE IF NOT EXISTS helenatrix CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
SET @users_exists=(SELECT COUNT(*) FROM information_schema.tables WHERE table_schema="tftp_helenatrix" AND table_name="users");
SET @audit_exists=(SELECT COUNT(*) FROM information_schema.tables WHERE table_schema="tftp_helenatrix" AND table_name="audit_log");
SET @sql=IF(@users_exists=1, "RENAME TABLE tftp_helenatrix.users TO helenatrix.users", "SELECT 1"); PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
SET @sql=IF(@audit_exists=1, "RENAME TABLE tftp_helenatrix.audit_log TO helenatrix.audit_log", "SELECT 1"); PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
UPDATE mysql.db SET Db="helenatrix" WHERE User="helenatrix" AND Db="tftp\\_helenatrix";
FLUSH PRIVILEGES;
DROP DATABASE IF EXISTS tftp_helenatrix;
SQL
'

docker compose -p "$new_project" up -d
echo "Migration completed. Verify Helenatrix before removing the legacy volumes."
