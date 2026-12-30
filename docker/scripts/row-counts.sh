#!/usr/bin/env bash
# Print the exact number of rows of every table, to compare two databases. Same settings as backup.sh.
set -euo pipefail
: "${PGUSER:?}" "${PGDATABASE:?}"
read -ra run <<<"${PG_EXEC:-}"
"${run[@]}" psql -X -A -t -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$PGDATABASE" <<'SQL'
SELECT format('SELECT %L, count(*) FROM %I.%I;', schemaname || '.' || tablename, schemaname, tablename)
FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema') ORDER BY 1 \gexec
SQL
