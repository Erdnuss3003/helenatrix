#!/bin/sh
set -eu

certificate_dir=/etc/helenatrix-tls
certificate="$certificate_dir/server.crt"
private_key="$certificate_dir/server.key"
mkdir -p "$certificate_dir"
chmod 700 "$certificate_dir"
mkdir -p /var/lib/helenatrix-web
chown www-data:www-data /var/lib/helenatrix-web
chmod 700 /var/lib/helenatrix-web

if [ ! -s "$certificate" ] || [ ! -s "$private_key" ]; then
    tls_ip="${HELENATRIX_TLS_IP:-}"
    case "$tls_ip" in *[!0-9a-fA-F:.]* ) tls_ip="" ;; esac
    subject_alt_name="DNS:localhost,IP:127.0.0.1"
    [ -z "$tls_ip" ] || subject_alt_name="$subject_alt_name,IP:$tls_ip"
    openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 825 \
        -subj "/CN=Helenatrix" \
        -addext "subjectAltName=$subject_alt_name" \
        -keyout "$private_key" -out "$certificate" >/dev/null 2>&1
    chmod 600 "$private_key"
    chmod 644 "$certificate"
fi

migration_attempt=0
until php /opt/helenatrix-database/migrate.php; do
    migration_attempt=$((migration_attempt + 1))
    if [ "$migration_attempt" -ge 30 ]; then
        echo "Database migration did not succeed after 30 attempts." >&2
        exit 1
    fi
    sleep 2
done

if [ "${1:-}" = "--init-only" ]; then exit 0; fi
php-fpm -D
exec "$@"
