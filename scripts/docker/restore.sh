#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
archive=""
passphrase_file="${HELENATRIX_BACKUP_PASSPHRASE_FILE:-}"
verify_only=false
assume_yes=false

usage() {
    echo "Usage: $0 BACKUP --passphrase-file FILE [--verify-only] [--yes]" >&2
}

[ "$#" -gt 0 ] || { usage; exit 2; }
archive=$1
shift
while [ "$#" -gt 0 ]; do
    case "$1" in
        --passphrase-file) [ "$#" -ge 2 ] || { usage; exit 2; }; passphrase_file=$2; shift 2 ;;
        --verify-only) verify_only=true; shift ;;
        --yes) assume_yes=true; shift ;;
        *) usage; exit 2 ;;
    esac
done

[ -f "$archive" ] || { echo "Backup file not found: $archive" >&2; exit 2; }
case "$archive" in *.enc) [ -n "$passphrase_file" ] && [ -s "$passphrase_file" ] || { echo "A non-empty passphrase file is required." >&2; exit 2; } ;; esac
archive="$(CDPATH= cd -- "$(dirname "$archive")" && pwd)/$(basename "$archive")"
command -v openssl >/dev/null 2>&1 || { echo "openssl is required." >&2; exit 2; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required." >&2; exit 2; }

# The directory must be visible to the Docker daemon. A systemd service can
# have a private /tmp which cannot be bind-mounted into compose run containers.
restore_root="${HELENATRIX_RESTORE_TMPDIR:-$(dirname "$archive")}"
work_dir="$(mktemp -d "$restore_root/.helenatrix-restore.XXXXXX")"
chmod 700 "$work_dir"
payload="$work_dir/backup.tar.gz"
services_stopped=false
cleanup() {
    if [ "$services_stopped" = true ]; then
        (cd "$project_dir" && docker compose up -d >/dev/null 2>&1) || true
    fi
    case "$work_dir" in "$restore_root"/.helenatrix-restore.*) rm -rf -- "$work_dir" ;; esac
}
trap cleanup EXIT HUP INT TERM

case "$archive" in
    *.enc) openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -md sha256 -pass "file:$passphrase_file" -in "$archive" -out "$payload" ;;
    *.tar.gz) cp -- "$archive" "$payload" ;;
    *) echo "Unsupported backup filename." >&2; exit 2 ;;
esac
tar tzf "$payload" | while IFS= read -r entry; do
    case "$entry" in
        MANIFEST|SHA256SUMS|database.sql|config.tar.gz|storage.tar.gz|uploads.tar.gz|ftp.tar.gz) ;;
        *) echo "Backup contains an unsafe or unexpected entry: $entry" >&2; exit 1 ;;
    esac
done
tar xzf "$payload" -C "$work_dir"
rm -f -- "$payload"

for required in MANIFEST SHA256SUMS database.sql config.tar.gz storage.tar.gz uploads.tar.gz; do
    [ -f "$work_dir/$required" ] || { echo "Backup is incomplete: $required is missing." >&2; exit 1; }
done
grep -Eqx 'format=(helenatrix|tftp-helenatrix)-appliance-backup' "$work_dir/MANIFEST" || { echo "Unsupported backup format." >&2; exit 1; }
backup_version="$(sed -n 's/^version=//p' "$work_dir/MANIFEST")"
case "$backup_version" in 2) volume_items="config storage uploads" ;; 3) volume_items="config storage uploads ftp" ;; *) echo "Unsupported backup version." >&2; exit 1 ;; esac
[ "$backup_version" = 2 ] || [ -f "$work_dir/ftp.tar.gz" ] || { echo "Backup is incomplete: ftp.tar.gz is missing." >&2; exit 1; }
(cd "$work_dir" && sha256sum -c SHA256SUMS)
for item in $volume_items; do
    tar tzf "$work_dir/$item.tar.gz" | while IFS= read -r entry; do
        case "$entry" in /*|../*|*/../*|*/..|..) echo "Unsafe path in $item archive: $entry" >&2; exit 1 ;; esac
    done
done

if [ "${HELENATRIX_AIO:-}" = 1 ] && [ "${HELENATRIX_REHEARSE:-}" = 1 ]; then
    bash /opt/aio/restore.sh "$work_dir" test
    exit 0
fi
if [ "$verify_only" = true ]; then
    echo "Backup verified successfully: $archive"
    exit 0
fi

if [ "$assume_yes" != true ]; then
    printf 'This replaces database, configuration, files, installation ID, and license. A safety backup is created first. Continue? [y/N] '
    read answer
    case "$answer" in y|Y|yes|YES) ;; *) exit 1 ;; esac
fi

cd "$project_dir"
if [ "${HELENATRIX_AIO:-}" = 1 ]; then
    [ ! -e /data/.restore ] || exit 1
    "$project_dir/scripts/docker/backup.sh" --passphrase-file "$passphrase_file"
    cp /data/config/backup-operation.json "$work_dir/operation.json"
    mv "$work_dir" /data/.restore
    exit 0
fi
[ -n "$passphrase_file" ] || export HELENATRIX_BACKUP_ENCRYPTION_ENABLED=false
safety_backup="$(HELENATRIX_BACKUP_PASSPHRASE_FILE="$passphrase_file" "$project_dir/scripts/docker/backup.sh" --passphrase-file "$passphrase_file" --retention-days 0)"
echo "Pre-restore safety backup: $safety_backup"

docker compose down
services_stopped=true
for item in $volume_items; do
    if [ "$item" = config ]; then
        # Never let archived scheduler state replace the ID of the restore that
        # is currently being processed. Older v2/v3 archives may contain it.
        docker compose run --rm --no-deps --user 0:0 --entrypoint sh -v "$work_dir:/backup:ro" server -c \
            "operation=/tmp/backup-operation.json; [ ! -f /app/config/backup-operation.json ] || cp /app/config/backup-operation.json \$operation; find /app/config -mindepth 1 -maxdepth 1 -exec rm -rf {} +; tar xzf /backup/config.tar.gz --exclude='./backup-operation.json' -C /app/config; [ ! -f \$operation ] || cp \$operation /app/config/backup-operation.json"
    else
        docker compose run --rm --no-deps --user 0:0 --entrypoint sh -v "$work_dir:/backup:ro" server -c "find /app/$item -mindepth 1 -maxdepth 1 -exec rm -rf {} + && tar xzf /backup/$item.tar.gz -C /app/$item"
    fi
done
docker compose up -d database
attempt=0
until docker compose exec -T database healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1; do
    attempt=$((attempt + 1)); [ "$attempt" -lt 60 ] || { echo "Database did not become ready. Safety backup: $safety_backup" >&2; exit 1; }; sleep 2
done
docker compose exec -T database sh -c 'mariadb -uroot -p"$MARIADB_ROOT_PASSWORD" -e "DROP DATABASE IF EXISTS helenatrix; CREATE DATABASE helenatrix CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"'
docker compose exec -T database sh -c 'mariadb -uroot -p"$MARIADB_ROOT_PASSWORD" helenatrix' < "$work_dir/database.sql"
docker compose up -d

attempt=0
until docker compose ps --status running --services | grep -qx server && docker compose ps --status running --services | grep -qx web; do
    attempt=$((attempt + 1)); [ "$attempt" -lt 60 ] || { echo "Services did not become ready. Safety backup: $safety_backup" >&2; exit 1; }; sleep 2
done
services_stopped=false
echo "Restore completed. Verify the web interface, files, users, and license status."
