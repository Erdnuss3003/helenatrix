#!/bin/sh
set -eu
mariadb --socket=/run/mysqld/mysql.sock -uroot -e 'SELECT 1 FROM helenatrix.users LIMIT 1' >/dev/null
curl -fsS --max-time 2 http://127.0.0.1:8081/api/health/live >/dev/null
curl -fsS --max-time 2 http://127.0.0.1:8080/login.php >/dev/null
