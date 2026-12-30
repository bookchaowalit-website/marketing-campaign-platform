#!/usr/bin/env bash
# Prove docker/scripts/backup.sh and restore.sh on the running test database: back it up, restore
# into a second, empty database, compare the rows of every table, and check both refusals.
# Usage: backup-roundtrip.sh <folder>      Started by run.sh.
set -euo pipefail
folder=${1:?usage: backup-roundtrip.sh <folder>}
scripts=$(cd "$(dirname "$0")/../docker/scripts" && pwd)
copy=restore_check
read -ra run <<<"${PG_EXEC:-}"
stop() { echo "round trip: $*" >&2; exit 1; }
refused() { # <words expected in the message> <file>
  local answer
  if answer=$(PGDATABASE=$copy bash "$scripts/restore.sh" "$2" 2>&1); then stop "accepted, but should be refused: $1"; fi
  [[ $answer == *"$1"* ]] || stop "wrong reason: $answer"
  echo "refused as it should: $answer"
}

before=$(bash "$scripts/row-counts.sh")
file=$(bash "$scripts/backup.sh" "$folder")
echo "backup: $(basename "$file"), $(wc -c <"$file") bytes"
"${run[@]}" createdb -U "$PGUSER" -T template0 "$copy"

mkdir -p "$folder/damaged"
cp "$file" "$file.sha256" "$folder/damaged/"
printf x >>"$folder/damaged/$(basename "$file")"
refused "checksum does not match" "$folder/damaged/$(basename "$file")"

PGDATABASE=$copy bash "$scripts/restore.sh" "$file"
after=$(PGDATABASE=$copy bash "$scripts/row-counts.sh")
[ "$before" = "$after" ] || { diff <(echo "$before") <(echo "$after") || true; stop "the row counts differ"; }
grep -E '^public\.(users|organizations|campaigns|email_subscribers|schema_migrations)\|' <<<"$after"
echo "same rows in $(wc -l <<<"$after") tables, $(awk -F'|' '{n += $2} END {print n}' <<<"$after") rows"
refused "is not empty" "$file"
