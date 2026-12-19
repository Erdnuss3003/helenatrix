#!/bin/sh
set -eu

version=${1:-}
output=${2:-}
case "$version" in
  v[0-9]*.[0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "Usage: $0 v0.0.0.0 OUTPUT.tar.gz" >&2; exit 2 ;;
esac
[ -n "$output" ] || { echo "Output path is required" >&2; exit 2; }

project_dir=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
work_dir=$(mktemp -d /var/tmp/helenatrix-release.XXXXXX)
cleanup() { rm -rf "$work_dir"; }
trap cleanup EXIT HUP INT TERM
cd "$project_dir"

server_image=helenatrix-server:$version
web_image=helenatrix-web:$version
database_image=helenatrix-database:$version
if [ "${HELENATRIX_SKIP_BUILD:-0}" != "1" ]; then
    env HELENATRIX_VERSION="$version" HELENATRIX_DATABASE_IMAGE="$database_image" HELENATRIX_SERVER_IMAGE="$server_image" HELENATRIX_WEB_IMAGE="$web_image" docker compose build --pull database server web
fi
docker image inspect "$database_image" >/dev/null
docker image inspect "$server_image" >/dev/null
docker image inspect "$web_image" >/dev/null
docker save -o "$work_dir/database-image.tar" "$database_image"
docker save -o "$work_dir/server-image.tar" "$server_image"
docker save -o "$work_dir/web-image.tar" "$web_image"

RELEASE_VERSION=$version DATABASE_IMAGE=$database_image SERVER_IMAGE=$server_image WEB_IMAGE=$web_image python3 - "$work_dir/release.json" <<'PY'
import json, os, sys
data={"schema":1,"product":"helenatrix","version":os.environ["RELEASE_VERSION"],"database_image":os.environ["DATABASE_IMAGE"],"server_image":os.environ["SERVER_IMAGE"],"web_image":os.environ["WEB_IMAGE"]}
with open(sys.argv[1], "w", encoding="utf-8") as handle:
    json.dump(data, handle, separators=(",", ":")); handle.write("\n")
PY

python3 -m json.tool "$work_dir/release.json" >/dev/null
tar czf "$output" -C "$work_dir" release.json database-image.tar server-image.tar web-image.tar
chmod 600 "$output"
printf '%s  %s\n' "$(sha256sum "$output" | awk '{print $1}')" "$output"
