#!/bin/sh
set -eu
project_dir="$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)"
exec "$project_dir/scripts/docker/restore.sh" "$@" --verify-only
