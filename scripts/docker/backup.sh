#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
backup_root="${HELENATRIX_BACKUP_DIR:-$project_dir/backups}"
passphrase_file="${HELENATRIX_BACKUP_PASSPHRASE_FILE:-}"
retention_days="${HELENATRIX_BACKUP_RETENTION_DAYS:-30}"
retention_daily="${HELENATRIX_BACKUP_RETENTION_DAILY:-7}"
retention_weekly="${HELENATRIX_BACKUP_RETENTION_WEEKLY:-4}"
retention_monthly="${HELENATRIX_BACKUP_RETENTION_MONTHLY:-12}"
reader_gid="${HELENATRIX_BACKUP_READER_GID:-}"
encryption_enabled="${HELENATRIX_BACKUP_ENCRYPTION_ENABLED:-true}"

usage() {
    echo "Usage: $0 --passphrase-file FILE [--backup-dir DIR] [--retention-days DAYS] [--retention-daily N] [--retention-weekly N] [--retention-monthly N] [--unencrypted]" >&2
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --passphrase-file) [ "$#" -ge 2 ] || { usage; exit 2; }; passphrase_file=$2; shift 2 ;;
        --backup-dir) [ "$#" -ge 2 ] || { usage; exit 2; }; backup_root=$2; shift 2 ;;
        --retention-days) [ "$#" -ge 2 ] || { usage; exit 2; }; retention_days=$2; shift 2 ;;
        --retention-daily) [ "$#" -ge 2 ] || { usage; exit 2; }; retention_daily=$2; shift 2 ;;
        --retention-weekly) [ "$#" -ge 2 ] || { usage; exit 2; }; retention_weekly=$2; shift 2 ;;
        --retention-monthly) [ "$#" -ge 2 ] || { usage; exit 2; }; retention_monthly=$2; shift 2 ;;
        --unencrypted) encryption_enabled=false; shift ;;
        *) usage; exit 2 ;;
    esac
done

case "$retention_days" in *[!0-9]*|'') echo "Retention days must be a non-negative integer." >&2; exit 2 ;; esac
for value in "$retention_daily" "$retention_weekly" "$retention_monthly"; do case "$value" in *[!0-9]*|'') echo "Retention generations must be positive integers." >&2; exit 2 ;; esac; done
case "$encryption_enabled" in true|false) ;; *) echo "Invalid backup encryption setting." >&2; exit 2 ;; esac
if [ "$encryption_enabled" = true ]; then
    [ -n "$passphrase_file" ] && [ -f "$passphrase_file" ] || { echo "A readable passphrase file is required." >&2; exit 2; }
    [ -s "$passphrase_file" ] || { echo "The passphrase file must not be empty." >&2; exit 2; }
fi
command -v openssl >/dev/null 2>&1 || { echo "openssl is required." >&2; exit 2; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required." >&2; exit 2; }

mkdir -p "$backup_root"
if [ -z "$reader_gid" ] && command -v stat >/dev/null 2>&1; then
    reader_gid="$(stat -c '%g' "$backup_root" 2>/dev/null || true)"
fi
if [ -n "$reader_gid" ]; then
    case "$reader_gid" in *[!0-9]*|'') echo "HELENATRIX_BACKUP_READER_GID must be numeric." >&2; exit 2 ;; esac
    chgrp "$reader_gid" "$backup_root"
    chmod 750 "$backup_root"
else
    chmod 700 "$backup_root"
fi
backup_root="$(CDPATH= cd -- "$backup_root" && pwd)"
timestamp="$(date -u +%Y%m%d-%H%M%S)"
work_dir="$backup_root/.tmp-$timestamp-$$"
if [ "$encryption_enabled" = true ]; then archive="$backup_root/helenatrix-$timestamp.tar.gz.enc"; else archive="$backup_root/helenatrix-$timestamp.tar.gz"; fi
complete=false
mkdir "$work_dir"
chmod 700 "$work_dir"

cleanup() {
    case "$work_dir" in "$backup_root"/.tmp-*) rm -rf -- "$work_dir" ;; esac
    if [ "$complete" != true ]; then
        case "$archive" in "$backup_root"/helenatrix-*.tar.gz|"$backup_root"/helenatrix-*.tar.gz.enc) rm -f -- "$archive" ;; esac
    fi
}
trap cleanup EXIT HUP INT TERM

run_compose() {
    compose_stderr="$work_dir/compose-stderr"
    if docker compose "$@" 2>"$compose_stderr"; then
        compose_status=0
    else
        compose_status=$?
    fi
    sed '/level=warning msg="volume .* already exists but was not created by Docker Compose/d' "$compose_stderr" >&2
    rm -f "$compose_stderr"
    return "$compose_status"
}

cd "$project_dir"
if [ "${HELENATRIX_AIO:-}" = 1 ]; then
    mariadb-dump --socket=/run/mysqld/mysql.sock -uroot --single-transaction --routines --triggers --events helenatrix > "$work_dir/database.sql"
    for item in config storage uploads ftp; do
        tar czf "$work_dir/$item.tar.gz" --exclude='./backup-operation.json' -C "/data/$item" .
    done
else
run_compose exec -T database sh -c 'mariadb-dump -uroot -p"$MARIADB_ROOT_PASSWORD" --single-transaction --routines --triggers --events helenatrix' > "$work_dir/database.sql"
for item in config storage uploads ftp; do
    if [ "$item" = config ]; then
        # Runtime coordination state belongs to the currently running appliance,
        # not to the durable configuration restored from an archive.
        run_compose run --rm --no-deps --user 0:0 --entrypoint sh -v "$work_dir:/backup" server -c \
            "tar czf /backup/$item.tar.gz --exclude='./backup-operation.json' -C /app/$item ." >/dev/null
    else
        run_compose run --rm --no-deps --user 0:0 --entrypoint sh -v "$work_dir:/backup" server -c "tar czf /backup/$item.tar.gz -C /app/$item ." >/dev/null
    fi
done
fi

(
    cd "$work_dir"
    sha256sum database.sql config.tar.gz storage.tar.gz uploads.tar.gz ftp.tar.gz > SHA256SUMS
    cat > MANIFEST <<EOF
format=helenatrix-appliance-backup
version=3
created_utc=$timestamp
encrypted=$encryption_enabled
includes=database,configuration,installation-identity,license,downloads,uploads,ftp-data
EOF
    if [ "$encryption_enabled" = true ]; then
        tar czf - MANIFEST SHA256SUMS database.sql config.tar.gz storage.tar.gz uploads.tar.gz ftp.tar.gz |
            openssl enc -aes-256-cbc -salt -pbkdf2 -iter 600000 -md sha256 -pass "file:$passphrase_file" -out "$archive"
    else
        tar czf "$archive" MANIFEST SHA256SUMS database.sql config.tar.gz storage.tar.gz uploads.tar.gz ftp.tar.gz
    fi
)
chmod 600 "$archive"
if [ -n "$reader_gid" ]; then
    chgrp "$reader_gid" "$archive"
    chmod 640 "$archive"
fi

if [ "$encryption_enabled" = true ]; then
    openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -md sha256 -pass "file:$passphrase_file" -in "$archive" | tar tzf - >/dev/null
else
    tar tzf "$archive" >/dev/null
fi

sh "$project_dir/scripts/docker/prune-backups.sh" "$backup_root" "$retention_daily" "$retention_weekly" "$retention_monthly"

complete=true
echo "$archive"
