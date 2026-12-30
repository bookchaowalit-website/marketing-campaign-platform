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

# A damaged file whose sidecar names an intact file beside it: the file to restore is checked.
cp "$file" "$folder/damaged/$(basename "$file")"
cp "$file" "$folder/damaged/renamed.dump"
printf x >>"$folder/damaged/renamed.dump"
cp "$file.sha256" "$folder/damaged/renamed.dump.sha256"
refused "checksum does not match" "$folder/damaged/renamed.dump"

# Two backups in the same second: one is kept whole, the other is refused.
mkdir -p "$folder/bin" "$folder/twice"
printf '#!/bin/sh\necho 20300101T000000Z\n' >"$folder/bin/date"
chmod +x "$folder/bin/date"
export PATH="$folder/bin:$PATH"
bash "$scripts/backup.sh" "$folder/twice" &
first=$!
bash "$scripts/backup.sh" "$folder/twice" &
second=$!
made=0
for backup in "$first" "$second"; do if wait "$backup"; then made=$((made + 1)); fi; done
export PATH="${PATH#"$folder/bin:"}"
[ "$made" = 1 ] || stop "$made of two backups with the same name reported success"
(cd "$folder/twice" && sha256sum --check --status ./*.sha256) || stop "the kept backup does not match its checksum"
[ "$(ls -A "$folder/twice" | wc -l)" -eq 2 ] || stop "left behind: $(ls -A "$folder/twice")"

# A backup that cannot take its name says so, and does not say the name is taken.
mkdir -p "$folder/broken" "$folder/nomove"
printf '#!/bin/sh\nexit 1\n' >"$folder/broken/mv"
chmod +x "$folder/broken/mv"
if answer=$(PATH="$folder/broken:$PATH" bash "$scripts/backup.sh" "$folder/nomove" 2>&1); then stop "reported success without a backup"; fi
[[ $answer == *"could not write"* ]] || stop "wrong reason: $answer"

PGDATABASE=$copy bash "$scripts/restore.sh" "$file"
after=$(PGDATABASE=$copy bash "$scripts/row-counts.sh")
[ "$before" = "$after" ] || { diff <(echo "$before") <(echo "$after") || true; stop "the row counts differ"; }
grep -E '^public\.(users|organizations|campaigns|email_subscribers|schema_migrations)\|' <<<"$after"
echo "same rows in $(wc -l <<<"$after") tables, $(awk -F'|' '{n += $2} END {print n}' <<<"$after") rows"
refused "is not empty" "$file"
