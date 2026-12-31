#!/usr/bin/env bash
# Start the whole platform, run the browser tests and the backup round trip, stop everything.
#
#   e2e/run.sh            without Docker: throwaway PostgreSQL, both APIs, built web server
#   e2e/run.sh --compose  the production compose file, under its own project name (CI)
#   e2e/run.sh ... -- <arguments for playwright test>
#
# Passwords and keys are random for each run and never printed. No mail provider is configured.
# Without Docker it needs go, python3 with api-python/requirements.txt, node 22+ and the PostgreSQL
# server programs. Elsewhere than on PATH: GO, PYTHON, POSTGRES_BIN. SKIP_BUILD=1 reuses the last web build.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
mode=native
if [ "${1:-}" = --compose ]; then mode=compose; shift; fi
if [ "${1:-}" = -- ]; then shift; fi

work=$(mktemp -d "${TMPDIR:-/tmp}/campaign-e2e.XXXXXX")
results=$here/test-results
mkdir -p "$results"
say() { printf '\n== %s\n' "$*"; }
stop() { echo "e2e: $*" >&2; exit 1; }
wait_for() { # <name> <url>
  for _ in $(seq 1 60); do
    if curl -fsS -o /dev/null --max-time 5 "$2" 2>/dev/null; then echo "$1 answers"; return; fi
    sleep 1
  done
  stop "$1 did not answer at $2; logs: $results"
}

database_password=$(openssl rand -hex 32)
signing_key=$(openssl rand -hex 32)

start_native() {
  local go=${GO:-go} python=${PYTHON:-python3} bin=${POSTGRES_BIN:-}
  local db_port=${E2E_DB_PORT:-55442} go_port=18080 grpc_port=18090 python_port=18081 web_port=13000
  [ -n "$bin" ] || bin=$(dirname "$(command -v initdb || ls -d /usr/lib/postgresql/*/bin/initdb 2>/dev/null | tail -n 1)")
  [ -x "$bin/initdb" ] || stop "no PostgreSQL server programs; set POSTGRES_BIN to the folder with initdb"
  export PATH="$bin:$PATH"
  local port
  for port in "$db_port" "$go_port" "$grpc_port" "$python_port" "$web_port"; do
    if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then stop "port $port is in use"; fi
  done

  # Only what a program is given reaches it, so no key of this machine's own shell does.
  clean() { env -i PATH="$PATH" HOME="$work" LANG=C.UTF-8 "$@"; }
  serve() { # <name> <NAME=value...> <command...>
    local name=$1; shift
    (cd "$work" && exec env -i PATH="$PATH" HOME="$work" LANG=C.UTF-8 "$@") >"$work/$name.log" 2>&1 &
    pids+=("$!")
  }

  say "PostgreSQL on 127.0.0.1:$db_port"
  (umask 077 && printf '%s' "$database_password" >"$work/pw")
  clean initdb -D "$work/pg" -U campaign --pwfile="$work/pw" -A scram-sha-256 -E UTF8 >"$work/initdb.log"
  clean pg_ctl -D "$work/pg" -w -l "$work/postgres.log" -o "-p $db_port -k $work -c listen_addresses=127.0.0.1" start >/dev/null
  export PGHOST=127.0.0.1 PGPORT=$db_port PGUSER=campaign PGPASSWORD=$database_password
  createdb -T template0 campaign
  export PGDATABASE=campaign PG_EXEC=""

  say "migrations (the second run must find nothing to do)"
  mkdir "$work/migrations"
  cp "$root"/api-go/migrations/*.up.sql "$work/migrations/"
  if [ "$(psql -X -A -t -c "SELECT count(*) FROM pg_available_extensions WHERE name = 'uuid-ossp'")" = 0 ]; then
    # A PostgreSQL without the contrib modules; api-go/internal/testdb does the same.
    sed -i "s/^CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";/CREATE FUNCTION uuid_generate_v4() RETURNS uuid LANGUAGE sql AS 'SELECT gen_random_uuid()';/" "$work/migrations/001_init.up.sql"
  fi
  MIGRATIONS_DIR=$work/migrations sh "$root/docker/scripts/migrate.sh"
  local again
  again=$(MIGRATIONS_DIR=$work/migrations sh "$root/docker/scripts/migrate.sh")
  case $again in *applied*) stop "a migration was applied twice" ;; *) echo "second run: $again" ;; esac

  say "build"
  (cd "$root/api-go" && GOTOOLCHAIN=local CGO_ENABLED=0 "$go" build -trimpath -o "$work/api" ./cmd/main.go)
  PYTHON=$python bash "$root/api-python/scripts/generate_grpc.sh"
  if [ -z "${SKIP_BUILD:-}" ]; then
    [ -d "$root/web/node_modules" ] || (cd "$root/web" && npm ci --no-audit --no-fund)
    (cd "$root/web" && NEXT_TELEMETRY_DISABLED=1 NEXT_PUBLIC_API_GO_URL=http://127.0.0.1:$go_port \
      NEXT_PUBLIC_API_PYTHON_URL=http://127.0.0.1:$python_port npm run build)
  fi
  # Next.js puts server.js one folder deeper when it finds a lock file above web/.
  local server=$root/web/.next/standalone/server.js
  [ -f "$server" ] || server=$root/web/.next/standalone/web/server.js
  [ -f "$server" ] || stop "the web build has no standalone server"
  cp -R "$root/web/.next/static" "$root/web/public" "$work/"
  mkdir -p "$(dirname "$server")/.next/static"
  cp -R "$work/static/." "$(dirname "$server")/.next/static/"
  cp -R "$work/public" "$(dirname "$server")/"

  say "start"
  E2E_BASE_URL=http://127.0.0.1:$web_port
  local address="postgresql://campaign@127.0.0.1:$db_port/campaign?sslmode=disable"
  serve api-go PORT=$go_port GRPC_PORT=$grpc_port DATABASE_URL="$address" PGPASSWORD="$database_password" \
    JWT_SECRET="$signing_key" FRONTEND_URL="$E2E_BASE_URL" "$work/api"
  serve api-python DATABASE_URL="$address" PGPASSWORD="$database_password" JWT_SECRET="$signing_key" \
    GRPC_SERVER_URL=127.0.0.1:$grpc_port PYTHONDONTWRITEBYTECODE=1 \
    "$python" -m uvicorn app.main:app --app-dir "$root/api-python" --host 127.0.0.1 --port "$python_port"
  serve web NODE_ENV=production PORT=$web_port HOSTNAME=127.0.0.1 "$(command -v node)" "$server"
  wait_for "Go API" "http://127.0.0.1:$go_port/health"
  wait_for "Python API" "http://127.0.0.1:$python_port/health"
  wait_for web "$E2E_BASE_URL/api/health"
}

stop_native() {
  local pid
  for pid in ${pids[@]+"${pids[@]}"}; do kill "$pid" 2>/dev/null || true; done
  for pid in ${pids[@]+"${pids[@]}"}; do wait "$pid" 2>/dev/null || true; done
  # The pid file is there from the first moment of a start, also when a signal cut that start short.
  [ ! -f "$work/pg/postmaster.pid" ] || pg_ctl -D "$work/pg" -w -m fast stop >/dev/null || keep_work=1
  local log
  for log in api-go api-python web postgres initdb; do
    [ ! -f "$work/$log.log" ] || cp "$work/$log.log" "$results/" || keep_work=1
  done
}

start_compose() {
  # Its own project: another stack on this machine keeps its containers and its volume.
  export COMPOSE_PROJECT_NAME=campaign-e2e PROD_ENV_FILE=$work/prod.env WEB_PORT=${E2E_WEB_PORT:-13000}
  E2E_BASE_URL=http://127.0.0.1:$WEB_PORT
  local file=$root/docker/docker-compose.prod.yml
  say "a missing secret stops the start"
  local answer
  if answer=$(docker compose --env-file /dev/null -f "$file" config 2>&1); then stop "compose accepted an empty env file"; fi
  echo "${answer##*$'\n'}"
  (umask 077 && printf 'POSTGRES_PASSWORD=%s\nJWT_SECRET=%s\nFRONTEND_URL=%s\nWEB_PORT=%s\n' \
    "$database_password" "$signing_key" "$E2E_BASE_URL" "$WEB_PORT" >"$PROD_ENV_FILE")
  say "build and start the production compose file"
  "$root/docker/prod.sh" build
  compose_started=1
  "$root/docker/prod.sh" up
  "$root/docker/prod.sh" status
  export PG_EXEC="docker compose --env-file $PROD_ENV_FILE -f $file exec -T db" PGUSER=campaign PGDATABASE=campaign
}

restart_compose() {
  say "the data is still there after the containers are replaced"
  local before after
  before=$("$root/docker/prod.sh" counts)
  "$root/docker/prod.sh" down
  "$root/docker/prod.sh" up
  after=$("$root/docker/prod.sh" counts)
  [ "$before" = "$after" ] || { diff <(echo "$before") <(echo "$after") || true; stop "rows changed over a restart"; }
  echo "same rows in $(wc -l <<<"$after") tables"
}

stop_compose() {
  [ -n "$compose_started" ] || return 0
  local command=(docker compose --env-file "$PROD_ENV_FILE" -f "$root/docker/docker-compose.prod.yml")
  "${command[@]}" logs --no-color >"$results/compose.log" 2>&1 || true
  "${command[@]}" down --volumes >/dev/null 2>&1 || keep_work=1 # the volume of project campaign-e2e only
}

# The database and the built API of one run are over 100 MB, and /tmp is memory on some machines.
# Kept when something did not stop (it still needs the folder) or a log could not be copied.
remove_work() {
  if [ -n "$keep_work" ]; then echo "e2e: the clean-up did not finish, left $work" >&2; else rm -rf -- "$work" || true; fi
}

pids=()
compose_started=""
keep_work=""
trap 'status=$?; stop_$mode; remove_work; echo "logs: $results"; exit $status' EXIT
trap 'exit 130' INT TERM

"start_$mode"
export E2E_BASE_URL

say "browser tests"
[ -d "$here/node_modules" ] || (cd "$here" && npm ci --no-audit --no-fund)
(cd "$here" && npx playwright test "$@")

say "backup round trip"
bash "$here/backup-roundtrip.sh" "$work/backups"
[ "$mode" = native ] || restart_compose

say "all passed"
