#!/bin/bash
set -Eeuo pipefail
umask 077
mkdir -p /data/{mysql,tls,web,config,storage,uploads,ftp,backups,external-storage,external-backups,updates}
chmod 755 /data /run/mysqld
chown mysql:mysql /data/mysql /run/mysqld
chmod 700 /data/mysql
chown helenatrix:helenatrix /data/{config,storage,uploads,ftp,backups,external-storage,external-backups,updates}
export HELENATRIX_DB_DSN='mysql:unix_socket=/run/mysqld/mysql.sock;dbname=helenatrix;charset=utf8mb4'
export HELENATRIX_DB_USER=helenatrix HELENATRIX_API_URL=http://127.0.0.1:8081
export HELENATRIX_SESSION_PATH=/ HELENATRIX_OIDC_CONFIG_PATH=/var/lib/helenatrix-web/oidc.json
if [[ ! -e /data/db-password ]]; then
    openssl rand -hex 32 > /data/db-password.tmp
    mv /data/db-password.tmp /data/db-password
fi
password=$(cat /data/db-password)
if [[ ! -s /data/backup.key ]]; then
    openssl rand -hex 32 > /data/backup.key.tmp
    mv /data/backup.key.tmp /data/backup.key
fi
[[ $password =~ ^[0-9a-f]{64}$ ]] || exit 1
if [[ ! -d /data/mysql/mysql ]]; then
    mariadb-install-db --user=mysql --datadir=/data/mysql --skip-test-db --auth-root-authentication-method=socket
fi
children=()
stop() {
    trap - EXIT TERM INT
    for pid in "${children[@]}"; do kill -TERM "$pid" 2>/dev/null || true; done
    for pid in "${children[@]}"; do wait "$pid" || true; done
    kill -TERM "$db" 2>/dev/null || true
    wait "$db" || true
}
umask 022
mariadbd --user=mysql --datadir=/data/mysql --skip-networking --socket=/run/mysqld/mysql.sock --pid-file=/run/mysqld/mysql.pid &
db=$!
trap stop EXIT
trap 'exit 0' TERM INT
sql=(mariadb --socket=/run/mysqld/mysql.sock -uroot)
for i in {1..60}; do
    if "${sql[@]}" -e 'SELECT 1' >/dev/null 2>&1; then break; fi
    kill -0 "$db"
    sleep 1
done
"${sql[@]}" <<SQL
CREATE DATABASE IF NOT EXISTS helenatrix CHARACTER SET utf8mb4;
CREATE USER IF NOT EXISTS 'helenatrix'@'localhost' IDENTIFIED BY '$password';
ALTER USER 'helenatrix'@'localhost' IDENTIFIED BY '$password';
GRANT ALL ON helenatrix.* TO 'helenatrix'@'localhost';
SQL
while true; do
children=()
HELENATRIX_DB_PASSWORD="$password" sh /opt/init-web --init-only
HELENATRIX_DB_PASSWORD="$password" php-fpm -F &
children+=($!)
su-exec helenatrix helenatrix-server -address "${HELENATRIX_TFTP_ADDRESS:-0.0.0.0:69}" \
 -root /app/storage -upload-root /app/uploads -config /app/config/helenatrix.json \
 -backup-dir /app/backups -storage-allowed-roots /app/storage,/app/uploads,/app/ftp,/app/external-storage \
 -update-manifest-url "${HELENATRIX_UPDATE_MANIFEST_URL:-}" -update-public-key "${HELENATRIX_UPDATE_PUBLIC_KEY:-}" \
 -update-token "${HELENATRIX_UPDATE_TOKEN:-}" -update-channel "${HELENATRIX_UPDATE_CHANNEL:-stable}" &
children+=($!)
nginx -g 'daemon off;' &
children+=($!)
sh /opt/aio/scheduler.sh &
children+=($!)
wait -n || true
if [[ -f /data/.restore/operation.json ]]; then
    for pid in "${children[@]}"; do kill -TERM "$pid" || true; done
    for pid in "${children[@]}"; do wait "$pid" || true; done
    children=()
    if bash /opt/aio/restore.sh /data/.restore; then result=success; else result=failed; fi
    php /opt/aio/result.php "$result"
    if [[ $result = success ]]; then
        rm -rf -- /data/.restore
    else
        mv /data/.restore "/data/.restore-failed-$(date +%s)"
    fi
    continue
fi
echo "Helenatrix service stopped unexpectedly" >&2
exit 1
done
