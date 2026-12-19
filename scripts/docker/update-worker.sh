#!/bin/sh
set -eu

# Compatibility entry point for existing installations whose systemd unit
# already references this stable path.
exec "$(dirname "$0")/update-worker-v2.sh" "$@"

project_dir=${HELENATRIX_PROJECT_DIR:-/opt/helenatrix}
project_name=${COMPOSE_PROJECT_NAME:-helenatrix}
volume_name=${HELENATRIX_UPDATE_VOLUME:-${project_name}_helenatrix-updates}
passphrase_file=${HELENATRIX_BACKUP_PASSPHRASE_FILE:-$project_dir/config/backup.passphrase}
lock_file=/run/helenatrix-update-worker.lock

command -v docker >/dev/null 2>&1 || { echo "docker is required" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "python3 is required" >&2; exit 1; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required" >&2; exit 1; }
command -v flock >/dev/null 2>&1 || { echo "flock is required" >&2; exit 1; }

exec 9>"$lock_file"
flock -n 9 || exit 0

updates_dir=$(docker volume inspect --format '{{.Mountpoint}}' "$volume_name")
request_file=$updates_dir/install-request.json
status_file=$updates_dir/install-status.json
[ -f "$request_file" ] || exit 0

write_status() {
    state=$1 version=${2:-} message=${3:-} started=${4:-} finished=${5:-}
    STATUS_STATE=$state STATUS_VERSION=$version STATUS_MESSAGE=$message STATUS_STARTED=$started STATUS_FINISHED=$finished \
        python3 - "$status_file.tmp" <<'PY'
import json, os, sys
data = {"state": os.environ["STATUS_STATE"]}
for key, env in (("version", "STATUS_VERSION"), ("message", "STATUS_MESSAGE"), ("startedAt", "STATUS_STARTED"), ("finishedAt", "STATUS_FINISHED")):
    if os.environ.get(env): data[key] = os.environ[env]
with open(sys.argv[1], "w", encoding="utf-8") as handle:
    json.dump(data, handle, separators=(",", ":")); handle.write("\n")
PY
    chmod 644 "$status_file.tmp"
    mv "$status_file.tmp" "$status_file"
}

request_values=$(python3 - "$request_file" <<'PY'
import json, os, re, sys
with open(sys.argv[1], encoding="utf-8") as handle: data=json.load(handle)
version=data.get("version", ""); filename=data.get("filename", ""); checksum=data.get("sha256", "")
if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+", version): raise SystemExit("invalid version")
if not re.fullmatch(r"[A-Za-z0-9._-]+", filename) or os.path.basename(filename) != filename: raise SystemExit("invalid filename")
if not re.fullmatch(r"[0-9a-f]{64}", checksum): raise SystemExit("invalid checksum")
print(version); print(filename); print(checksum)
PY
)
version=$(printf '%s\n' "$request_values" | sed -n '1p')
filename=$(printf '%s\n' "$request_values" | sed -n '2p')
expected_sha=$(printf '%s\n' "$request_values" | sed -n '3p')
artifact=$updates_dir/$filename
started=$(date -u +%Y-%m-%dT%H:%M:%SZ)

fail() {
    message=$1
    write_status failed "$version" "$message" "$started" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    mv "$request_file" "$updates_dir/install-request.failed.json" 2>/dev/null || true
    echo "$message" >&2
    exit 1
}

[ -f "$artifact" ] || fail "staged artifact is missing"
actual_sha=$(sha256sum "$artifact" | awk '{print $1}')
[ "$actual_sha" = "$expected_sha" ] || fail "staged artifact checksum changed"

work_dir=$(mktemp -d /var/tmp/helenatrix-update.XXXXXX)
env_backup=$work_dir/env.before
cleanup() { rm -rf "$work_dir"; }
trap cleanup EXIT HUP INT TERM

tar tzf "$artifact" > "$work_dir/archive-entries"
for entry in release.json server-image.tar web-image.tar; do
    grep -Fxq "$entry" "$work_dir/archive-entries" || fail "release package is missing $entry"
done
[ "$(wc -l < "$work_dir/archive-entries")" -eq 3 ] || fail "release package contains unexpected files"
tar --no-same-owner --no-same-permissions -xzf "$artifact" -C "$work_dir" release.json server-image.tar web-image.tar

release_values=$(python3 - "$work_dir/release.json" "$version" <<'PY'
import json, re, sys
with open(sys.argv[1], encoding="utf-8") as handle: data=json.load(handle)
version=sys.argv[2]
expected={"schema":1,"product":"helenatrix","version":version,"server_image":"helenatrix-server:"+version,"web_image":"helenatrix-web:"+version}
if data != expected: raise SystemExit("release metadata mismatch")
print(data["server_image"]); print(data["web_image"])
PY
) || fail "release metadata is invalid"
server_image=$(printf '%s\n' "$release_values" | sed -n '1p')
web_image=$(printf '%s\n' "$release_values" | sed -n '2p')

write_status installing "$version" "creating encrypted pre-update backup" "$started" ""
cd "$project_dir"
[ -s "$passphrase_file" ] || fail "backup passphrase file is unavailable"
./scripts/docker/backup.sh --passphrase-file "$passphrase_file" >/dev/null || fail "pre-update backup failed"

cp .env "$env_backup"
docker load -i "$work_dir/server-image.tar" >/dev/null || fail "server image import failed"
docker load -i "$work_dir/web-image.tar" >/dev/null || fail "web image import failed"
docker image inspect "$server_image" >/dev/null 2>&1 || fail "expected server image tag is missing"
docker image inspect "$web_image" >/dev/null 2>&1 || fail "expected web image tag is missing"

set_env() {
    key=$1 value=$2
    sed -i "/^${key}=/d" .env
    printf '%s=%s\n' "$key" "$value" >> .env
}
set_env HELENATRIX_VERSION "$version"
set_env HELENATRIX_SERVER_IMAGE "$server_image"
set_env HELENATRIX_WEB_IMAGE "$web_image"

write_status installing "$version" "switching containers" "$started" ""
if ! docker compose up -d --no-build --remove-orphans; then
    cp "$env_backup" .env
    docker compose up -d --no-build --remove-orphans || true
    fail "container switch failed; previous configuration restored"
fi

healthy=false
for _ in $(seq 1 60); do
    server_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-server-1 2>/dev/null || true)
    web_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-web-1 2>/dev/null || true)
    database_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-database-1 2>/dev/null || true)
    if [ "$server_health" = healthy ] && [ "$web_health" = healthy ] && [ "$database_health" = healthy ]; then healthy=true; break; fi
    sleep 2
done

if [ "$healthy" != true ]; then
    cp "$env_backup" .env
    docker compose up -d --no-build --remove-orphans || true
    fail "healthcheck failed; rollback to previous images requested"
fi

write_status succeeded "$version" "update installed and healthchecks passed" "$started" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
mv "$request_file" "$updates_dir/install-request.completed.json"
echo "Helenatrix update $version installed successfully"
