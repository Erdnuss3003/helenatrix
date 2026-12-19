#!/bin/sh
set -eu

[ "$(id -u)" -eq 0 ] || { echo "Run this script with sudo." >&2; exit 1; }
project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
secret_dir="/etc/helenatrix"
passphrase_file="$secret_dir/backup.passphrase"
reader_gid="${HELENATRIX_BACKUP_READER_GID:-20001}"
case "$reader_gid" in *[!0-9]*|'') echo "HELENATRIX_BACKUP_READER_GID must be numeric." >&2; exit 1 ;; esac
backup_host_path="${HELENATRIX_BACKUP_HOST_PATH:-}"
external_backup_host_path="${HELENATRIX_EXTERNAL_BACKUP_HOST_PATH:-}"
if [ -z "$backup_host_path" ] && [ -f "$project_dir/.env" ]; then
    backup_host_path="$(sed -n 's/^HELENATRIX_BACKUP_HOST_PATH=//p' "$project_dir/.env" | tail -1)"
fi
if [ -z "$external_backup_host_path" ] && [ -f "$project_dir/.env" ]; then
    external_backup_host_path="$(sed -n 's/^HELENATRIX_EXTERNAL_BACKUP_HOST_PATH=//p' "$project_dir/.env" | tail -1)"
fi
[ -n "$external_backup_host_path" ] || external_backup_host_path="$project_dir/external-backups"
case "$external_backup_host_path" in *[[:space:]]*) echo "HELENATRIX_EXTERNAL_BACKUP_HOST_PATH must not contain whitespace." >&2; exit 1 ;; esac
case "$external_backup_host_path" in /*) ;; *) external_backup_host_path="$project_dir/$external_backup_host_path" ;; esac
mkdir -p "$external_backup_host_path"
external_backup_host_path="$(CDPATH= cd -- "$external_backup_host_path" && pwd)"
if [ "$external_backup_host_path" = "$project_dir/external-backups" ]; then
    chgrp "$reader_gid" "$external_backup_host_path"
    chmod 770 "$external_backup_host_path"
else
    echo "External backup mount permissions are managed by the host mount: $external_backup_host_path"
fi
[ -n "$backup_host_path" ] || backup_host_path="$project_dir/backups"
case "$backup_host_path" in *[[:space:]]*) echo "HELENATRIX_BACKUP_HOST_PATH must not contain whitespace." >&2; exit 1 ;; esac
case "$backup_host_path" in /*) ;; *) backup_host_path="$project_dir/$backup_host_path" ;; esac
mkdir -p "$backup_host_path"
backup_host_path="$(CDPATH= cd -- "$backup_host_path" && pwd)"
chgrp "$reader_gid" "$backup_host_path"
chmod 750 "$backup_host_path"
find "$backup_host_path" -maxdepth 1 -type f \( -name 'helenatrix-*.tar.gz.enc' -o -name 'helenatrix-*.tar.gz' -o -name 'tftp-helenatrix-*.tar.gz.enc' -o -name 'tftp-helenatrix-*.tar.gz' \) -exec chgrp "$reader_gid" {} + -exec chmod 640 {} +

mkdir -p "$secret_dir"
chmod 700 "$secret_dir"
if [ ! -s "$passphrase_file" ]; then
    umask 077
    openssl rand -base64 48 > "$passphrase_file"
fi
chmod 600 "$passphrase_file"

cat > /etc/systemd/system/helenatrix-backup.service <<EOF
[Unit]
Description=Helenatrix configurable backup scheduler
Requires=docker.service
After=docker.service

[Service]
Type=oneshot
WorkingDirectory=$project_dir
Environment=HELENATRIX_BACKUP_PASSPHRASE_FILE=$passphrase_file
Environment=HELENATRIX_BACKUP_READER_GID=$reader_gid
Environment=HELENATRIX_BACKUP_HOST_PATH=$backup_host_path
ExecStart=$project_dir/scripts/docker/backup-scheduler.sh
PrivateTmp=true
NoNewPrivileges=true
EOF

cat > /etc/systemd/system/helenatrix-backup.timer <<EOF
[Unit]
Description=Minutely Helenatrix backup schedule check

[Timer]
OnBootSec=2m
OnUnitActiveSec=1m
Persistent=true
Unit=helenatrix-backup.service

[Install]
WantedBy=timers.target
EOF

systemctl daemon-reload
systemctl enable --now helenatrix-backup.timer
echo "Configurable backup scheduler installed. Passphrase: $passphrase_file"
echo "Store a protected copy of this passphrase away from the server. Without it, backups cannot be restored."
systemctl disable --now helenatrix-restore-rehearsal.timer >/dev/null 2>&1 || true
rm -f /etc/systemd/system/helenatrix-restore-rehearsal.timer /etc/systemd/system/helenatrix-restore-rehearsal.service
systemctl daemon-reload
systemctl list-timers helenatrix-backup.timer --no-pager
