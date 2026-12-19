#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
backup_root="${HELENATRIX_BACKUP_DIR:-$project_dir/backups}"
passphrase_file="${HELENATRIX_BACKUP_PASSPHRASE_FILE:-}"

while [ "$#" -gt 0 ]; do
    case "$1" in
        --passphrase-file) [ "$#" -ge 2 ] || exit 2; passphrase_file=$2; shift 2 ;;
        --backup-dir) [ "$#" -ge 2 ] || exit 2; backup_root=$2; shift 2 ;;
        *) echo "Usage: $0 --passphrase-file FILE [--backup-dir DIR]" >&2; exit 2 ;;
    esac
done

[ -d "$backup_root" ] || { echo "Backup directory not found: $backup_root" >&2; exit 1; }
latest="$(find "$backup_root" -maxdepth 1 -type f \( -name 'helenatrix-*.tar.gz.enc' -o -name 'helenatrix-*.tar.gz' -o -name 'tftp-helenatrix-*.tar.gz.enc' -o -name 'tftp-helenatrix-*.tar.gz' \) -printf '%T@ %p\n' | sort -n | tail -1 | cut -d' ' -f2-)"
[ -n "$latest" ] || { echo "No Helenatrix backup found." >&2; exit 1; }
if [ "${HELENATRIX_AIO:-}" = 1 ]; then
    export HELENATRIX_REHEARSE=1
    exec "$project_dir/scripts/docker/restore.sh" "$latest" --passphrase-file "$passphrase_file" --verify-only
fi
exec "$project_dir/scripts/docker/rehearse-restore.sh" "$latest" --passphrase-file "$passphrase_file"
