#!/usr/bin/env bash
# Write one backup of the database: <folder>/<database>-<UTC time>.dump and its .sha256.
# Usage: backup.sh <folder>
# Needs PGUSER and PGDATABASE. PG_EXEC is an optional prefix that runs the PostgreSQL tools
# elsewhere; docker/prod.sh sets it to "docker compose ... exec -T db".
set -euo pipefail
folder=${1:?usage: backup.sh <folder>}
: "${PGUSER:?}" "${PGDATABASE:?}"
read -ra run <<<"${PG_EXEC:-}"
umask 077
mkdir -p "$folder"
name="$PGDATABASE-$(date -u +%Y%m%dT%H%M%SZ).dump"
exists() { echo "backup: $folder/$name exists already" >&2; exit 1; }
[ ! -e "$folder/$name" ] || exists
# A temporary file of its own, so that two backups at the same time never write into each other.
partial=$(mktemp "$folder/.backup.XXXXXX")
trap 'rm -f "$partial"' EXIT

"${run[@]}" pg_dump --format=custom --no-owner --no-privileges -U "$PGUSER" -d "$PGDATABASE" >"$partial"
"${run[@]}" pg_restore --list <"$partial" >/dev/null # a cut-off file has no readable list
# mv -n never replaces a file that is there, also on a disk without hard links. It does not
# always say so in its exit code, so the temporary file tells whether the name was taken.
mv -n "$partial" "$folder/$name" || true
if [ -e "$partial" ]; then
  [ ! -e "$folder/$name" ] || exists
  echo "backup: could not write $folder/$name" >&2
  exit 1
fi
(cd "$folder" && sha256sum "$name" >"$name.sha256")
echo "$folder/$name"
