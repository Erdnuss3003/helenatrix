#!/bin/sh
set -eu

project_dir=${HELENATRIX_PROJECT_DIR:-/opt/helenatrix}
project_name=${COMPOSE_PROJECT_NAME:-helenatrix}
volume_name=${HELENATRIX_UPDATE_VOLUME:-${project_name}_helenatrix-updates}
passphrase_file=${HELENATRIX_BACKUP_PASSPHRASE_FILE:-$project_dir/config/backup.passphrase}
lock_file=${HELENATRIX_UPDATE_LOCK_FILE:-/run/helenatrix-update-worker.lock}
switch_timeout_seconds=${HELENATRIX_UPDATE_SWITCH_TIMEOUT_SECONDS:-180}

for command_name in docker python3 sha256sum flock timeout; do
    command -v "$command_name" >/dev/null 2>&1 || { echo "$command_name is required" >&2; exit 1; }
done
case "$switch_timeout_seconds" in ''|*[!0-9]*) echo "invalid update switch timeout" >&2; exit 1 ;; esac
[ "$switch_timeout_seconds" -ge 30 ] && [ "$switch_timeout_seconds" -le 900 ] || { echo "update switch timeout must be between 30 and 900 seconds" >&2; exit 1; }
exec 9>"$lock_file"
flock -n 9 || exit 0

updates_dir=$(docker volume inspect --format '{{.Mountpoint}}' "$volume_name")
request_file=$updates_dir/install-request.json
status_file=$updates_dir/install-status.json
[ -f "$request_file" ] || exit 0
work_dir=$(mktemp -d /var/tmp/helenatrix-update.XXXXXX)
cleanup() { rm -rf "$work_dir"; }
trap cleanup EXIT HUP INT TERM

python3 - "$request_file" > "$work_dir/request.tsv" <<'PY'
import json, os, re, sys
with open(sys.argv[1], encoding="utf-8") as handle: data=json.load(handle)
steps=data.get("steps")
current=data.get("currentVersion", "")
if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+", current): raise SystemExit("invalid current version")
if not isinstance(steps, list) or not steps: raise SystemExit("verified update steps are required")
if len(steps) > 32: raise SystemExit("too many update steps")
print(current)
position=current
for step in steps:
    from_version=step.get("fromVersion", ""); version=step.get("version", ""); filename=step.get("filename", ""); checksum=step.get("sha256", ""); size=step.get("size", 0)
    if from_version != position: raise SystemExit("update step chain is discontinuous")
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+", version): raise SystemExit("invalid version")
    if not re.fullmatch(r"[A-Za-z0-9._-]+", filename) or os.path.basename(filename) != filename: raise SystemExit("invalid filename")
    if not re.fullmatch(r"[0-9a-fA-F]{64}", checksum): raise SystemExit("invalid checksum")
    if not isinstance(size, int) or size < 1 or size > 8 << 30: raise SystemExit("invalid artifact size")
    current_parts=tuple(map(int, position[1:].split("."))); parts=tuple(map(int, version[1:].split(".")))
    if parts <= current_parts: raise SystemExit("update steps are not strictly increasing")
    print(f"{from_version}\t{version}\t{filename}\t{checksum.lower()}\t{size}")
    position=version
PY

requested_current_version=$(sed -n '1p' "$work_dir/request.tsv")
tail -n +2 "$work_dir/request.tsv" > "$work_dir/steps.tsv"
total_steps=$(wc -l < "$work_dir/steps.tsv" | tr -d ' ')
target_version=$(tail -n 1 "$work_dir/steps.tsv" | cut -f2)
started=$(date -u +%Y-%m-%dT%H:%M:%SZ)

write_status() {
    status_state=$1 status_version=${2:-} status_message=${3:-} status_started_at=${4:-} status_finished=${5:-} status_current_step=${6:-} status_total=${7:-}
    STATUS_STATE=$status_state STATUS_VERSION=$status_version STATUS_MESSAGE=$status_message STATUS_STARTED=$status_started_at STATUS_FINISHED=$status_finished STATUS_CURRENT_STEP=$status_current_step STATUS_TOTAL_STEPS=$status_total \
        python3 - "$status_file.tmp" <<'PY'
import json, os, sys
data={"state":os.environ["STATUS_STATE"]}
for key, env in (("version","STATUS_VERSION"),("message","STATUS_MESSAGE"),("startedAt","STATUS_STARTED"),("finishedAt","STATUS_FINISHED")):
    if os.environ.get(env): data[key]=os.environ[env]
for key, env in (("currentStep","STATUS_CURRENT_STEP"),("totalSteps","STATUS_TOTAL_STEPS")):
    if os.environ.get(env): data[key]=int(os.environ[env])
with open(sys.argv[1], "w", encoding="utf-8") as handle:
    json.dump(data, handle, separators=(",", ":")); handle.write("\n")
PY
    chmod 644 "$status_file.tmp"
    mv "$status_file.tmp" "$status_file"
}

fail() {
    failure_message=$1 failure_step=${2:-}
    write_status failed "$target_version" "$failure_message" "$started" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$failure_step" "$total_steps"
    mv "$request_file" "$updates_dir/install-request.failed.json" 2>/dev/null || true
    echo "$failure_message" >&2
    exit 1
}

set_env() { key=$1 value=$2; sed -i "/^${key}=/d" .env; printf '%s=%s\n' "$key" "$value" >> .env; }
compose_up() { timeout "$switch_timeout_seconds" docker compose up -d --no-build --remove-orphans; }
containers_healthy() {
    for _ in $(seq 1 60); do
        server_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-server-1 2>/dev/null || true)
        web_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-web-1 2>/dev/null || true)
        database_health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' helenatrix-database-1 2>/dev/null || true)
        if [ "$server_health" = healthy ] && [ "$web_health" = healthy ] && [ "$database_health" = healthy ]; then return 0; fi
        sleep 2
    done
    return 1
}

cd "$project_dir"
[ -s "$passphrase_file" ] || fail "backup passphrase file is unavailable"
installed_version=$(sed -n 's/^HELENATRIX_VERSION=//p' .env)
[ "$installed_version" = "$requested_current_version" ] || fail "installed version changed after update approval; refusing stale or skipped update path"
step_number=0
exec 3< "$work_dir/steps.tsv"
while IFS="$(printf '\t')" read -r from_version version filename expected_sha expected_size <&3; do
    step_number=$((step_number + 1))
    installed_version=$(sed -n 's/^HELENATRIX_VERSION=//p' .env)
    echo "update step $step_number/$total_steps: $from_version -> $version (installed: $installed_version)"
    [ "$installed_version" = "$from_version" ] || fail "step $step_number/$total_steps: expected $from_version but found $installed_version" "$step_number"
    artifact=$updates_dir/$filename
    [ -f "$artifact" ] || fail "step $step_number/$total_steps: staged artifact is missing" "$step_number"
    actual_sha=$(sha256sum "$artifact" | awk '{print $1}')
    [ "$actual_sha" = "$expected_sha" ] || fail "step $step_number/$total_steps: staged checksum changed" "$step_number"
    actual_size=$(wc -c < "$artifact" | tr -d ' ')
    [ "$actual_size" = "$expected_size" ] || fail "step $step_number/$total_steps: staged size changed" "$step_number"

    step_dir=$work_dir/step-$step_number
    mkdir "$step_dir"
    tar tzf "$artifact" > "$step_dir/archive-entries" || fail "step $step_number/$total_steps: invalid release archive" "$step_number"
    for entry in release.json database-image.tar server-image.tar web-image.tar; do grep -Fxq "$entry" "$step_dir/archive-entries" || fail "step $step_number/$total_steps: release is missing $entry" "$step_number"; done
    [ "$(wc -l < "$step_dir/archive-entries")" -eq 4 ] || fail "step $step_number/$total_steps: unexpected archive files" "$step_number"
    tar --no-same-owner --no-same-permissions -xzf "$artifact" -C "$step_dir" release.json database-image.tar server-image.tar web-image.tar || fail "step $step_number/$total_steps: extraction failed" "$step_number"
    release_values=$(python3 - "$step_dir/release.json" "$version" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as handle: data=json.load(handle)
version=sys.argv[2]
expected={"schema":1,"product":"helenatrix","version":version,"database_image":"helenatrix-database:"+version,"server_image":"helenatrix-server:"+version,"web_image":"helenatrix-web:"+version}
if data != expected: raise SystemExit("release metadata mismatch")
print(data["database_image"]); print(data["server_image"]); print(data["web_image"])
PY
    ) || fail "step $step_number/$total_steps: invalid release metadata" "$step_number"
    database_image=$(printf '%s\n' "$release_values" | sed -n '1p'); server_image=$(printf '%s\n' "$release_values" | sed -n '2p'); web_image=$(printf '%s\n' "$release_values" | sed -n '3p')

    write_status installing "$target_version" "step $step_number/$total_steps: encrypted backup before $version" "$started" "" "$step_number" "$total_steps"
    ./scripts/docker/backup.sh --passphrase-file "$passphrase_file" >/dev/null || fail "step $step_number/$total_steps: pre-update backup failed" "$step_number"
    env_backup=$step_dir/env.before
    cp .env "$env_backup"
    docker load -i "$step_dir/database-image.tar" >/dev/null || fail "step $step_number/$total_steps: database image import failed" "$step_number"
    docker load -i "$step_dir/server-image.tar" >/dev/null || fail "step $step_number/$total_steps: server image import failed" "$step_number"
    docker load -i "$step_dir/web-image.tar" >/dev/null || fail "step $step_number/$total_steps: web image import failed" "$step_number"
    docker image inspect "$database_image" >/dev/null 2>&1 || fail "step $step_number/$total_steps: database image is missing" "$step_number"
    docker image inspect "$server_image" >/dev/null 2>&1 || fail "step $step_number/$total_steps: server image is missing" "$step_number"
    docker image inspect "$web_image" >/dev/null 2>&1 || fail "step $step_number/$total_steps: web image is missing" "$step_number"
    set_env HELENATRIX_VERSION "$version"; set_env HELENATRIX_DATABASE_IMAGE "$database_image"; set_env HELENATRIX_SERVER_IMAGE "$server_image"; set_env HELENATRIX_WEB_IMAGE "$web_image"
    write_status installing "$target_version" "step $step_number/$total_steps: switching to $version" "$started" "" "$step_number" "$total_steps"
    if ! compose_up || ! containers_healthy; then
        cp "$env_backup" .env
        compose_up || true
        containers_healthy || true
        fail "step $step_number/$total_steps failed; previous working version restored" "$step_number"
    fi
done
exec 3<&-

write_status succeeded "$target_version" "all $total_steps update steps installed and healthchecks passed" "$started" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$total_steps" "$total_steps"
mv "$request_file" "$updates_dir/install-request.completed.json"
echo "Helenatrix update path to $target_version installed successfully in $total_steps step(s)"
