#!/bin/sh
set -eu

project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
version="${1:-$(tr -d '\r\n' < "$project_dir/VERSION")}"
output_dir="${2:-$project_dir/dist}"
case "$version" in v[0-9]*.[0-9]*.[0-9]*.[0-9]*) ;; *) echo "Version must use v0.0.0.0 format." >&2; exit 1 ;; esac
server_image="helenatrix-server:$version"
web_image="helenatrix-web:$version"
database_image="helenatrix-database:$version"
docker image inspect "$server_image" >/dev/null
docker image inspect "$web_image" >/dev/null
docker image inspect "$database_image" >/dev/null
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM
root="$work/helenatrix-$version"
mkdir -p "$root/images" "$root/database/migrations" "$root/scripts/docker" "$root/scripts/ci" "$output_dir"
sed "s/__VERSION__/$version/g" "$project_dir/deploy/install-bundle/compose.yaml" > "$root/compose.yaml"
sed "s/__VERSION__/$version/g" "$project_dir/deploy/install-bundle/.env.example" > "$root/.env.example"
if grep -R -n '__VERSION__' "$root/compose.yaml" "$root/.env.example"; then
    echo "Install bundle contains an unresolved version placeholder." >&2
    exit 1
fi
cp "$project_dir/deploy/install-bundle/install.sh" "$root/install.sh"
cp "$project_dir/deploy/trust/helenatrix-release-public.pem" "$root/helenatrix-release-public.pem"
cp "$project_dir/database/schema.sql" "$root/database/schema.sql"
cp "$project_dir/database/migrate.php" "$root/database/migrate.php"
cp "$project_dir/database/migrations/"*.sql "$root/database/migrations/"
cp "$project_dir/scripts/docker/"*.sh "$root/scripts/docker/"
cp "$project_dir/scripts/ci/backup-restore-acceptance.sh" "$root/scripts/ci/"
cp "$project_dir/scripts/ci/backup-failure-acceptance.sh" "$root/scripts/ci/"
printf '%s\n' "$version" > "$root/VERSION"
[ ! -f "$project_dir/CHANGELOG.md" ] || cp "$project_dir/CHANGELOG.md" "$root/CHANGELOG.md"
[ ! -f "$project_dir/THIRD_PARTY_NOTICES.txt" ] || cp "$project_dir/THIRD_PARTY_NOTICES.txt" "$root/THIRD_PARTY_NOTICES.txt"
chmod 750 "$root/install.sh" "$root/scripts/docker/"*.sh "$root/scripts/ci/"*.sh
docker save -o "$root/images/helenatrix-server.tar" "$server_image"
docker save -o "$root/images/helenatrix-web.tar" "$web_image"
docker save -o "$root/images/helenatrix-database.tar" "$database_image"
(cd "$root" && sha256sum images/helenatrix-database.tar images/helenatrix-server.tar images/helenatrix-web.tar > IMAGE-SHA256SUMS)
archive="$output_dir/helenatrix-$version-install-linux-amd64.tar.gz"
tar -C "$work" -czf "$archive" "helenatrix-$version"
(cd "$output_dir" && sha256sum "$(basename "$archive")" > "$(basename "$archive").sha256")
printf '%s\n' "$archive"
