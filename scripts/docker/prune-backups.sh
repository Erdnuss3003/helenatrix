#!/bin/sh
set -eu

backup_dir=${1:-}
daily=${2:-7}
weekly=${3:-4}
monthly=${4:-12}
grace_minutes=${5:-60}
[ -d "$backup_dir" ] || { echo "Backup directory does not exist: $backup_dir" >&2; exit 2; }
for value in "$daily" "$weekly" "$monthly"; do
    case "$value" in *[!0-9]*|'') echo "Retention generations must be positive integers." >&2; exit 2 ;; esac
    [ "$value" -ge 1 ] || { echo "Retention generations must be at least one." >&2; exit 2; }
done
case "$grace_minutes" in *[!0-9]*|'') echo "Retention grace period must be a non-negative integer." >&2; exit 2 ;; esac

state="$(mktemp -d "${TMPDIR:-/tmp}/helenatrix-retention.XXXXXX")"
trap 'rm -rf -- "$state"' EXIT HUP INT TERM
: > "$state/keep"
: > "$state/days"
: > "$state/weeks"
: > "$state/months"
now_epoch="$(date -u +%s)"

for file in "$backup_dir"/helenatrix-????????-??????.tar.gz "$backup_dir"/helenatrix-????????-??????.tar.gz.enc; do
    [ -f "$file" ] && basename "$file"
done | sort -r > "$state/all"
while IFS= read -r name; do
    stamp=${name#helenatrix-}
    day=${stamp%%-*}
    case "$day" in *[!0-9]*|'') continue ;; esac
    clock=${stamp#*-}
    clock=${clock%%.*}
    formatted_stamp=$(printf '%s%s\n' "$day" "$clock" | sed 's/^\(....\)\(..\)\(..\)\(..\)\(..\)\(..\)$/\1-\2-\3 \4:\5:\6 UTC/')
    file_epoch="$(date -u -d "$formatted_stamp" +%s 2>/dev/null || printf 0)"
    month=${day%??}
    formatted_day=$(printf '%s\n' "$day" | sed 's/^\(....\)\(..\)\(..\)$/\1-\2-\3/')
    week=$(date -d "$formatted_day" +%G-W%V 2>/dev/null || true)
    # An API workflow may create, verify and restore the same archive in
    # separate scheduler passes. Never prune a fresh archive between steps.
    if [ "$grace_minutes" -gt 0 ] && [ "$file_epoch" -gt 0 ] && [ "$((now_epoch - file_epoch))" -lt "$((grace_minutes * 60))" ]; then
        printf '%s\n' "$name" >> "$state/keep"
        grep -Fxq "$day" "$state/days" || printf '%s\n' "$day" >> "$state/days"
        [ -z "$week" ] || grep -Fxq "$week" "$state/weeks" || printf '%s\n' "$week" >> "$state/weeks"
        grep -Fxq "$month" "$state/months" || printf '%s\n' "$month" >> "$state/months"
        continue
    fi
    keep=false
    if ! grep -Fxq "$day" "$state/days" && [ "$(wc -l < "$state/days")" -lt "$daily" ]; then printf '%s\n' "$day" >> "$state/days"; keep=true; fi
    if [ -n "$week" ] && ! grep -Fxq "$week" "$state/weeks" && [ "$(wc -l < "$state/weeks")" -lt "$weekly" ]; then printf '%s\n' "$week" >> "$state/weeks"; keep=true; fi
    if ! grep -Fxq "$month" "$state/months" && [ "$(wc -l < "$state/months")" -lt "$monthly" ]; then printf '%s\n' "$month" >> "$state/months"; keep=true; fi
    [ "$keep" = false ] || printf '%s\n' "$name" >> "$state/keep"
done < "$state/all"

while IFS= read -r name; do
    grep -Fxq "$name" "$state/keep" || rm -f -- "$backup_dir/$name"
done < "$state/all"
