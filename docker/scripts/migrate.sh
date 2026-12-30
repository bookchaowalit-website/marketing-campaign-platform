#!/bin/sh
# Apply api-go/migrations/*.up.sql in order, each exactly once.
#
# Connection: PGHOST, PGPORT, PGUSER, PGDATABASE, PGPASSWORD. Files: MIGRATIONS_DIR.
# One transaction per file covers the file and its record, so a failed file leaves nothing behind.
# The run holds a lock, so a second run waits and then finds nothing to do.
# The record is the schema_migrations table of golang-migrate, which api-go/Makefile uses.
set -eu
: "${PGHOST:?migrate: PGHOST is not set}" "${PGUSER:?migrate: PGUSER is not set}" "${PGDATABASE:?migrate: PGDATABASE is not set}"
dir=${MIGRATIONS_DIR:-/migrations}

plan() {
  cat <<'SQL'
\set ON_ERROR_STOP on
SET client_min_messages = warning;
SELECT pg_advisory_lock(727001) \g /dev/null
DO $$
BEGIN
  IF to_regclass('public.schema_migrations') IS NULL
     AND EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public') THEN
    RAISE EXCEPTION 'migrate: this database has tables but no record of its migrations. Nothing was changed.';
  END IF;
END $$;
CREATE TABLE IF NOT EXISTS schema_migrations (version bigint PRIMARY KEY, dirty boolean NOT NULL);
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM schema_migrations WHERE dirty) THEN
    RAISE EXCEPTION 'migrate: an earlier migration stopped half way (schema_migrations.dirty). Repair it by hand first.';
  END IF;
END $$;
SQL
  last=0
  for file in "$dir"/*.up.sql; do
    [ -f "$file" ] || { echo "migrate: no migrations in $dir" >&2; exit 1; }
    name=$(basename "$file")
    number=$(printf '%s' "${name%%_*}" | sed 's/^0*//')
    case $number in '' | *[!0-9]*) echo "migrate: $name has no number" >&2; exit 1 ;; esac
    [ "$number" -gt "$last" ] || { echo "migrate: two migrations have number $number" >&2; exit 1; }
    cat <<SQL
SELECT COALESCE(max(version), 0) < $number AS todo FROM schema_migrations \gset
\if :todo
BEGIN;
\i '$file'
INSERT INTO schema_migrations VALUES ($number, false);
DELETE FROM schema_migrations WHERE version < $number;
COMMIT;
\echo applied $name
\endif
SQL
    last=$number
  done
  echo "SELECT 'schema version ' || max(version) FROM schema_migrations;"
}

script=$(plan) # a problem in the file names stops here, before the database is touched
printf '%s\n' "$script" | psql -X -q -A -t
