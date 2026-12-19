#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
passphrase_file="${HELENATRIX_BACKUP_PASSPHRASE_FILE:-}"
state_dir="${HELENATRIX_BACKUP_STATE_DIR:-/var/lib/helenatrix-backup}"
config_url="${HELENATRIX_CONFIG_URL:-http://127.0.0.1:8081/api/config/backup-schedule}"
status_url="${HELENATRIX_STATUS_URL:-http://127.0.0.1:8081/api/backup-status}"
operation_url="${HELENATRIX_OPERATION_URL:-http://127.0.0.1:8081/api/backups/operation}"
sftp_upload_url="${HELENATRIX_SFTP_UPLOAD_URL:-http://127.0.0.1:8081/api/backups/sftp/upload}"
mounted_upload_url="${HELENATRIX_MOUNTED_UPLOAD_URL:-http://127.0.0.1:8081/api/backups/mounted/upload}"

[ -s "$passphrase_file" ] || { echo "Backup passphrase file is missing." >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "curl is required." >&2; exit 1; }
command -v flock >/dev/null 2>&1 || { echo "flock is required." >&2; exit 1; }
mkdir -p "$state_dir"
chmod 700 "$state_dir"
exec 9>"$state_dir/scheduler.lock"
flock -n 9 || exit 0

configuration="$(curl --fail --silent --show-error --max-time 10 "$config_url")"
setting() { printf '%s\n' "$configuration" | sed -n "s/^$1=//p" | head -1; }
backup_enabled="$(setting backup_enabled)"
backup_directory="$(setting backup_directory)"
backup_encryption_enabled="$(setting backup_encryption_enabled)"
backup_time="$(setting backup_time)"
retention_days="$(setting backup_retention_days)"
retention_daily="$(setting backup_retention_daily)"
retention_weekly="$(setting backup_retention_weekly)"
retention_monthly="$(setting backup_retention_monthly)"
rehearsal_enabled="$(setting rehearsal_enabled)"
rehearsal_weekday="$(setting rehearsal_weekday)"
rehearsal_time="$(setting rehearsal_time)"
sftp_enabled="$(setting sftp_enabled)"
mounted_backup_enabled="$(setting mounted_backup_enabled)"
case "$backup_enabled:$rehearsal_enabled" in true:true|true:false|false:true|false:false) ;; *) echo "Invalid scheduler enable flags." >&2; exit 1 ;; esac
case "$backup_encryption_enabled" in true|false) ;; *) echo "Invalid backup encryption setting." >&2; exit 1 ;; esac
case "$sftp_enabled" in true|false) ;; *) echo "Invalid SFTP backup setting." >&2; exit 1 ;; esac
case "$mounted_backup_enabled" in true|false) ;; *) echo "Invalid mounted backup setting." >&2; exit 1 ;; esac
case "$backup_directory" in ""|.) backup_directory=. ;; /*|../*|*/../*|*/..|*\\*) echo "Invalid backup directory." >&2; exit 1 ;; esac
backup_root="${HELENATRIX_BACKUP_HOST_PATH:-$project_dir/backups}"
case "$backup_root" in /*) ;; *) backup_root="$project_dir/$backup_root" ;; esac
[ "$backup_directory" = . ] || backup_root="$backup_root/$backup_directory"
export HELENATRIX_BACKUP_DIR="$backup_root"
export HELENATRIX_BACKUP_ENCRYPTION_ENABLED="$backup_encryption_enabled"
case "$backup_time:$rehearsal_time" in [0-2][0-9]:[0-5][0-9]:[0-2][0-9]:[0-5][0-9]) ;; *) echo "Invalid scheduler times." >&2; exit 1 ;; esac
case "$retention_days" in *[!0-9]*|'') echo "Invalid backup retention." >&2; exit 1 ;; esac
for value in "$retention_daily" "$retention_weekly" "$retention_monthly"; do case "$value" in *[!0-9]*|'') echo "Invalid backup retention generations." >&2; exit 1 ;; esac; done
case "$rehearsal_weekday" in 1|2|3|4|5|6|7) ;; *) echo "Invalid rehearsal weekday." >&2; exit 1 ;; esac
last_backup="$(cat "$state_dir/last-backup" 2>/dev/null || true)"
last_rehearsal="$(cat "$state_dir/last-rehearsal" 2>/dev/null || true)"
last_backup_attempt="$(cat "$state_dir/last-backup-attempt" 2>/dev/null || true)"
last_rehearsal_attempt="$(cat "$state_dir/last-rehearsal-attempt" 2>/dev/null || true)"
[ -n "$last_backup_attempt" ] || last_backup_attempt="$last_backup"
[ -n "$last_rehearsal_attempt" ] || last_rehearsal_attempt="$last_rehearsal"
today="$(date +%Y-%m-%d)"
week="$(date +%G-W%V)"
current_time="$(date +%H:%M)"
current_weekday="$(date +%u)"
time_minutes() {
    hour="${1%:*}"
    minute="${1#*:}"
    hour="${hour#0}"
    minute="${minute#0}"
    [ -n "$hour" ] || hour=0
    [ -n "$minute" ] || minute=0
    printf '%s\n' "$((hour * 60 + minute))"
}
current_minutes="$(time_minutes "$current_time")"
backup_minutes="$(time_minutes "$backup_time")"
rehearsal_minutes="$(time_minutes "$rehearsal_time")"
backup_due=0
rehearsal_due=0
if [ "$backup_enabled" = true ] && [ "$last_backup_attempt" != "$today" ] && [ "$current_minutes" -ge "$backup_minutes" ]; then backup_due=1; fi
if [ "$rehearsal_enabled" = true ] && [ "$last_rehearsal_attempt" != "$week" ]; then
    if [ "$current_weekday" -gt "$rehearsal_weekday" ] || { [ "$current_weekday" -eq "$rehearsal_weekday" ] && [ "$current_minutes" -ge "$rehearsal_minutes" ]; }; then rehearsal_due=1; fi
fi

report_status() {
    kind=$1
    result=$2
    message=$3
    curl --fail --silent --show-error --max-time 10 \
        --data-urlencode "kind=$kind" \
        --data-urlencode "status=$result" \
        --data-urlencode "timestamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
        --data-urlencode "message=$message" \
        "$status_url" >/dev/null || echo "Could not report $kind status to Helenatrix API." >&2
}

run_task() {
    kind=$1
    attempt_file=$2
    attempt_value=$3
    success_file=$4
    shift 4
    output_file="$state_dir/$kind-output.tmp"
    printf '%s\n' "$attempt_value" > "$attempt_file"
    if "$@" >"$output_file" 2>&1; then
        message="$(tail -n 20 "$output_file")"
        cat "$output_file"
        printf '%s\n' "$attempt_value" > "$success_file"
        report_status "$kind" success "$message"
        rm -f "$output_file"
        return 0
    else
        result=$?
    fi
    message="$(tail -n 20 "$output_file")"
    cat "$output_file" >&2
    report_status "$kind" failed "$message"
    rm -f "$output_file"
    return "$result"
}

create_backup() {
    output="$("$project_dir/scripts/docker/backup.sh" --passphrase-file "$passphrase_file" --retention-days "$retention_days" --retention-daily "$retention_daily" --retention-weekly "$retention_weekly" --retention-monthly "$retention_monthly")" || return $?
    printf '%s\n' "$output"
    archive="$(printf '%s\n' "$output" | tail -n 1)"
    name="$(basename "$archive")"
    if [ "$sftp_enabled" = true ]; then
        curl --fail --silent --show-error --max-time 330 -X POST "$sftp_upload_url?name=$name" >/dev/null
        printf 'SFTP upload completed: %s\n' "$name"
    fi
    if [ "$mounted_backup_enabled" = true ]; then
        curl --fail --silent --show-error --max-time 600 -X POST "$mounted_upload_url?name=$name" >/dev/null
        printf 'Mounted backup copy completed: %s\n' "$name"
    fi
    printf '%s\n' "$archive"
}

failed=0
if [ "$backup_due" = 1 ]; then
    run_task backup "$state_dir/last-backup-attempt" "$today" "$state_dir/last-backup" \
        create_backup || failed=1
fi
if [ "$rehearsal_due" = 1 ]; then
    run_task rehearsal "$state_dir/last-rehearsal-attempt" "$week" "$state_dir/last-rehearsal" \
        "$project_dir/scripts/docker/rehearse-latest-backup.sh" --passphrase-file "$passphrase_file" --backup-dir "$backup_root" || failed=1
fi

report_operation() {
    operation_id=$1
    operation_action=$2
    operation_name=$3
    operation_status=$4
    operation_message=$5
    attempts=0
    while ! curl --fail --silent --show-error --max-time 10 \
        --data-urlencode "id=$operation_id" \
        --data-urlencode "action=$operation_action" \
        --data-urlencode "name=$operation_name" \
        --data-urlencode "status=$operation_status" \
        --data-urlencode "message=$operation_message" \
        "$operation_url" >/dev/null; do
        attempts=$((attempts + 1))
        [ "$attempts" -lt 60 ] || return 1
        sleep 2
    done
}

operation="$(curl --fail --silent --show-error --max-time 10 "$operation_url?format=scheduler")"
operation_setting() { printf '%s\n' "$operation" | sed -n "s/^$1=//p" | head -1; }
operation_id="$(operation_setting id)"
operation_action="$(operation_setting action)"
operation_name="$(operation_setting name)"
operation_status="$(operation_setting status)"
if [ "$operation_status" = pending ] && [ -n "$operation_id" ]; then
    case "$operation_id" in *[!a-f0-9]*|'') echo "Invalid backup operation ID." >&2; failed=1 ;; esac
    [ "${#operation_id}" -eq 32 ] || { echo "Invalid backup operation ID length." >&2; failed=1; }
    case "$operation_action:$operation_name" in
        create:) ;;
        verify:helenatrix-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9].tar.gz|verify:helenatrix-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9].tar.gz.enc) ;;
        restore:helenatrix-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9].tar.gz|restore:helenatrix-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9][0-9][0-9][0-9].tar.gz.enc) ;;
        *) echo "Invalid backup operation." >&2; failed=1 ;;
    esac
    if [ "$failed" = 0 ] && report_operation "$operation_id" "$operation_action" "$operation_name" running "Operation started"; then
        operation_output="$state_dir/operation-output.tmp"
        operation_result=0
        case "$operation_action" in
            create) create_backup >"$operation_output" 2>&1 || operation_result=$? ;;
            verify) "$project_dir/scripts/docker/verify-backup.sh" "$backup_root/$operation_name" --passphrase-file "$passphrase_file" >"$operation_output" 2>&1 || operation_result=$? ;;
            restore) "$project_dir/scripts/docker/restore.sh" "$backup_root/$operation_name" --passphrase-file "$passphrase_file" --yes >"$operation_output" 2>&1 || operation_result=$? ;;
        esac
        if [ "${HELENATRIX_AIO:-}" = 1 ] && [ -f /data/.restore/operation.json ]; then exit 0; fi
        operation_message="$(tail -n 40 "$operation_output")"
        cat "$operation_output"
        if [ "$operation_action" = create ] && [ "$operation_result" -eq 0 ]; then
            operation_name="$(basename "$(tail -n 1 "$operation_output")")"
        fi
        if [ "$operation_result" -eq 0 ]; then
            report_operation "$operation_id" "$operation_action" "$operation_name" success "$operation_message" || failed=1
        else
            report_operation "$operation_id" "$operation_action" "$operation_name" failed "$operation_message" || true
            failed=1
        fi
        rm -f "$operation_output"
    fi
fi
exit "$failed"
