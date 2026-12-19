#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
archive="${1:-}"
passphrase_file="${HELENATRIX_BACKUP_PASSPHRASE_FILE:-}"
database_image="${HELENATRIX_REHEARSAL_DATABASE_IMAGE:-mariadb:11.4.13-noble}"

usage() {
    echo "Usage: $0 BACKUP --passphrase-file FILE" >&2
}

[ -n "$archive" ] || { usage; exit 2; }
shift
while [ "$#" -gt 0 ]; do
    case "$1" in
        --passphrase-file) [ "$#" -ge 2 ] || { usage; exit 2; }; passphrase_file=$2; shift 2 ;;
        *) usage; exit 2 ;;
    esac
done
[ -f "$archive" ] || { echo "Backup file not found: $archive" >&2; exit 2; }
[ -n "$passphrase_file" ] && [ -s "$passphrase_file" ] || { echo "A non-empty passphrase file is required." >&2; exit 2; }

"$project_dir/scripts/docker/restore.sh" "$archive" --passphrase-file "$passphrase_file" --verify-only >/dev/null

test_root="$(mktemp -d "${TMPDIR:-/tmp}/helenatrix-rehearsal.XXXXXX")"
suffix="$(date -u +%Y%m%d%H%M%S)-$$"
container="helenatrix-restore-test-$suffix"
volume="helenatrix-restore-test-$suffix"
database_password="$(openssl rand -hex 24)"

cleanup() {
    docker rm -f "$container" >/dev/null 2>&1 || true
    docker volume rm -f "$volume" >/dev/null 2>&1 || true
    case "$test_root" in "${TMPDIR:-/tmp}"/helenatrix-rehearsal.*) rm -rf -- "$test_root" ;; esac
}
trap cleanup EXIT HUP INT TERM

openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -md sha256 -pass "file:$passphrase_file" -in "$archive" -out "$test_root/backup.tar.gz"
tar xzf "$test_root/backup.tar.gz" -C "$test_root"
rm -f -- "$test_root/backup.tar.gz"

volume_items="config storage uploads"
[ ! -f "$test_root/ftp.tar.gz" ] || volume_items="$volume_items ftp"
for item in $volume_items; do
    mkdir "$test_root/$item"
    tar xzf "$test_root/$item.tar.gz" -C "$test_root/$item"
done

docker volume create "$volume" >/dev/null
docker run -d --name "$container" --network none \
    -e MARIADB_ROOT_PASSWORD="$database_password" \
    -e MARIADB_DATABASE=helenatrix \
    -v "$volume:/var/lib/mysql" \
    "$database_image" >/dev/null

attempt=0
until docker exec "$container" healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 60 ]; then
        docker logs "$container" >&2 || true
        echo "Temporary rehearsal database did not become ready." >&2
        exit 1
    fi
    sleep 2
done

docker exec -i "$container" mariadb -uroot -p"$database_password" helenatrix < "$test_root/database.sql"
docker exec "$container" mariadb-check -uroot -p"$database_password" --all-databases --check-upgrade >/dev/null
table_count="$(docker exec "$container" mariadb -N -uroot -p"$database_password" -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='helenatrix';")"
case "$table_count" in *[!0-9]*|'') echo "Could not determine restored table count." >&2; exit 1 ;; esac
[ "$table_count" -gt 0 ] || { echo "Restored database contains no tables." >&2; exit 1; }

config_files="$(find "$test_root/config" -type f | wc -l | tr -d ' ')"
download_files="$(find "$test_root/storage" -type f | wc -l | tr -d ' ')"
upload_files="$(find "$test_root/uploads" -type f | wc -l | tr -d ' ')"
ftp_files=0
[ ! -d "$test_root/ftp" ] || ftp_files="$(find "$test_root/ftp" -type f | wc -l | tr -d ' ')"

echo "Isolated restore rehearsal completed successfully."
echo "Database tables: $table_count"
echo "Configuration files: $config_files"
echo "Download files: $download_files"
echo "Upload files: $upload_files"
echo "FTP files: $ftp_files"
