#!/bin/bash
set -euo pipefail
umask 077
cd "$1"
sql=(mariadb --socket=/run/mysqld/mysql.sock)
key=$(openssl rand -hex 24)
cleanup() {
    "${sql[@]}" -e "DROP DATABASE IF EXISTS htx_rehearsal; DROP USER IF EXISTS 'htx_check'@'localhost';"
}
trap cleanup EXIT
cleanup
"${sql[@]}" -e "CREATE DATABASE htx_rehearsal; CREATE USER 'htx_check'@'localhost' IDENTIFIED BY '$key'; GRANT ALL ON htx_rehearsal.* TO 'htx_check'@'localhost';"
MYSQL_PWD="$key" "${sql[@]}" --binary-mode --local-infile=0 -uhtx_check htx_rehearsal < database.sql
"${sql[@]}" -e 'SELECT COUNT(*) FROM htx_rehearsal.users'
items=(config storage uploads)
if [[ -f ftp.tar.gz ]]; then items+=(ftp); fi
for item in "${items[@]}"; do
    mkdir "$item"
    tar --no-same-owner --no-same-permissions -xzf "$item.tar.gz" -C "$item"
    [[ -z $(find "$item" ! -type d ! -type f -print -quit) ]]
    chown -R helenatrix:helenatrix "$item"
done
if [[ ${2:-} == test ]]; then exit 0; fi
mariadb-dump --socket=/run/mysqld/mysql.sock --single-transaction helenatrix > before.sql
mkdir before
moved=()
rollback() {
    trap - ERR
    for item in "${moved[@]}"; do
        if [[ -d /data/$item ]]; then mv "/data/$item" "failed-$item"; fi
        mv "before/$item" /data/
    done
    "${sql[@]}" helenatrix < before.sql
    exit 1
}
trap rollback ERR
MYSQL_PWD="$(cat /data/db-password)" "${sql[@]}" --binary-mode --local-infile=0 -uhelenatrix helenatrix < database.sql
for item in "${items[@]}"; do
    mv "/data/$item" before/
    moved+=("$item")
    mv "$item" /data/
done
trap - ERR
