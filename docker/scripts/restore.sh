#!/usr/bin/env bash
# Restore a backup into an EMPTY database. It never replaces data: a database that holds
# anything is refused, and a failed restore leaves it empty.
# Usage: restore.sh <file.dump>      Same settings as backup.sh.
set -euo pipefail
file=${1:?usage: restore.sh <file.dump>}
: "${PGUSER:?}" "${PGDATABASE:?}"
read -ra run <<<"${PG_EXEC:-}"
[ -f "$file" ] || { echo "restore: $file does not exist" >&2; exit 1; }
[ -f "$file.sha256" ] || { echo "restore: $file.sha256 is missing, so the backup cannot be checked" >&2; exit 1; }
# The sum in the sidecar is compared with this very file, whatever name the sidecar holds.
read -r recorded _ <"$file.sha256" || true
actual=$(sha256sum <"$file")
[ "$recorded" = "${actual%% *}" ] ||
  { echo "restore: the checksum does not match; the backup is damaged. Nothing was changed." >&2; exit 1; }

objects=$("${run[@]}" psql -X -A -t -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$PGDATABASE" <<'SQL'
SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema')
     + (SELECT count(*) FROM pg_namespace
        WHERE nspname NOT LIKE 'pg\_%' AND nspname NOT IN ('public', 'information_schema'));
SQL
)
[ "$objects" = 0 ] ||
  { echo "restore: database $PGDATABASE is not empty ($objects objects). Nothing was changed." >&2; exit 1; }

"${run[@]}" pg_restore --single-transaction --exit-on-error --no-owner --no-privileges -U "$PGUSER" -d "$PGDATABASE" <"$file"
echo "restored $file into $PGDATABASE"
