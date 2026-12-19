#!/bin/sh
set -eu
export HELENATRIX_AIO=1 HELENATRIX_BACKUP_HOST_PATH=/data/backups HELENATRIX_BACKUP_STATE_DIR=/data/scheduler
export HELENATRIX_BACKUP_PASSPHRASE_FILE=/data/backup.key
export HELENATRIX_BACKUP_READER_GID=$(id -g helenatrix)
while true; do
    if curl -fs http://127.0.0.1:8081/api/health/live >/dev/null; then
        /opt/scripts/docker/backup-scheduler.sh || echo "Backup scheduler failed" >&2
        if [ -f /data/.restore/operation.json ]; then exit 0; fi
    fi
    sleep 10
done
