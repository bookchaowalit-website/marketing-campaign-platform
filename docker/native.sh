#!/usr/bin/env bash
# The platform without Docker, for one person on their own Linux machine: PostgreSQL, both APIs and
# the web site as systemd user services. Everything listens on 127.0.0.1 only. See RUNBOOK.md.
#
# No mail, SMS, ad or shop provider is passed to the programs, whatever the settings say: this
# installation cannot send anything to anyone.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
base=$HOME/.local/share/marketing-platform
settings=$HOME/.config/marketing-platform
units=$HOME/.config/systemd/user
name=marketing-platform
web_port=3400 go_port=18180 grpc_port=18190 python_port=18181 db_port=15432
services=("$name-db" "$name-api-go" "$name-api-python" "$name-web")

usage() {
  cat <<'TEXT'
usage: docker/native.sh <command>
  install          build the current commit, back up, switch to it and start; goes back if it fails
  status           services, version and health
  logs [service]   db, api-go, api-python or web (default: all)
  admin <email>    give an account that signed up the admin role
  backup           write a backup now (a timer does it every night)
  check-backup     restore the newest backup into a scratch database and compare the row counts
  counts           rows in every table
  stop | start     the data stays
install needs go (the version in api-go/go.mod), npm, node 22+, python 3.11 and the PostgreSQL 16 server programs. Elsewhere than on
PATH: GO, NPM, NODE, PYTHON, and POSTGRES_BIN for the folder with initdb.
TEXT
}
stop() { echo "native: $*" >&2; exit 1; }

# The database password stays in files only this user can read, never in an argument.
database() {
  unset "${!PG@}" # left over from work on another database
  export PGHOST=127.0.0.1 PGPORT=$db_port PGUSER=campaign PGDATABASE=campaign PG_EXEC=""
  export PGPASSFILE=$settings/pgpass PATH="$base/postgres/pginstall/bin:$PATH"
}

healthy() { curl -fsS --noproxy '*' -o /dev/null --max-time 5 "http://127.0.0.1:$1" 2>/dev/null; }
all_healthy() {
  # An answer alone could come from another program on the same port.
  local service
  for service in "${services[@]}"; do systemctl --user is-active --quiet "$service" || return 1; done
  healthy "$go_port/health" && healthy "$python_port/health" && healthy "$web_port/api/health"
}
wait_until_healthy() {
  local _
  for _ in $(seq 1 60); do all_healthy && return 0; sleep 2; done
  return 1
}

make_settings() {
  mkdir -p "$settings" "$base/releases" "$base/run" "$base/backups"
  chmod 700 "$settings" "$base"
  [ -f "$settings/pgpass" ] || (umask 077 && printf '127.0.0.1:%s:*:campaign:%s\n' "$db_port" "$(openssl rand -hex 32)" >"$settings/pgpass")
  [ -f "$settings/app.env" ] || (umask 077 && printf 'JWT_SECRET=%s\nUNSUBSCRIBE_SIGNING_KEY=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" >"$settings/app.env")
  chmod 600 "$settings/pgpass" "$settings/app.env"
}

make_database() {
  if [ ! -x "$base/postgres/pginstall/bin/postgres" ]; then
    local bin=${POSTGRES_BIN:-}
    [ -n "$bin" ] || bin=$(dirname "$(command -v initdb || true)")
    [ -x "$bin/initdb" ] || stop "no PostgreSQL server programs; set POSTGRES_BIN"
    # Only a folder that holds PostgreSQL alone is copied, never all of /usr.
    case $(readlink -f "$bin/..") in / | /usr | /usr/local) stop "$bin is shared with other programs; set POSTGRES_BIN to the PostgreSQL folder, such as /usr/lib/postgresql/16/bin" ;; esac
    # A copy: the original may live in a cache that is cleaned. Its libraries sit two folders up.
    rm -rf "$base/postgres.new"
    mkdir -p "$base/postgres.new"
    cp -a "$bin/.." "$base/postgres.new/pginstall"
    [ ! -d "$bin/../../../pgserver.libs" ] || cp -a "$bin/../../../pgserver.libs" "$base/pgserver.libs"
    mv "$base/postgres.new" "$base/postgres"
  fi
  [ -f "$base/data/PG_VERSION" ] && return
  [ ! -e "$base/data" ] || stop "$base/data exists but holds no database; look at it first"
  local fresh=$base/data.new
  rm -rf "$fresh"
  (umask 077 && cut -d: -f5 "$settings/pgpass" >"$settings/.pw")
  env -i PATH="$base/postgres/pginstall/bin:$PATH" HOME="$HOME" LANG=C.UTF-8 \
    initdb -D "$fresh" -U campaign --pwfile="$settings/.pw" -A scram-sha-256 -E UTF8 >/dev/null
  rm -f "$settings/.pw"
  mv "$fresh" "$base/data"
}

build() { # <release folder>
  local target=$1 root work
  root=$(dirname "$here")
  work=$target.partial
  rm -rf "$work"
  mkdir -p "$work/api-python" "$work/migrations" "$work/scripts" "$work/web"
  echo "build: Go API"
  (cd "$root/api-go" && GOTOOLCHAIN=local CGO_ENABLED=0 "${GO:-go}" build -trimpath -o "$work/api" ./cmd/main.go)
  cp "$root"/api-go/migrations/*.up.sql "$work/migrations/"
  cp "$here"/scripts/*.sh "$work/scripts/"
  # This PostgreSQL may come without the contrib modules; api-go/internal/testdb does the same.
  if [ ! -f "$base/postgres/pginstall/share/postgresql/extension/uuid-ossp.control" ]; then
    sed -i "s/^CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";/CREATE FUNCTION uuid_generate_v4() RETURNS uuid LANGUAGE sql AS 'SELECT gen_random_uuid()';/" "$work/migrations/001_init.up.sql"
  fi
  echo "build: Python API"
  "${PYTHON:-python3.11}" -m venv "$work/venv"
  "$work/venv/bin/python" -m pip install --quiet --disable-pip-version-check -r "$root/api-python/requirements.txt"
  PYTHON=$work/venv/bin/python bash "$root/api-python/scripts/generate_grpc.sh"
  cp -R "$root/api-python/app" "$work/api-python/"
  echo "build: web"
  (cd "$root/web" && PATH="$(dirname "$(command -v "${NODE:-node}")"):$PATH" && "${NPM:-npm}" ci --no-audit --no-fund --silent && NEXT_TELEMETRY_DISABLED=1 \
    NEXT_PUBLIC_API_GO_URL=http://127.0.0.1:$go_port NEXT_PUBLIC_API_PYTHON_URL=http://127.0.0.1:$python_port \
    "${NPM:-npm}" run build >"$work/web-build.log" 2>&1) || stop "the web build failed; see $work/web-build.log"
  cp -R "$root/web/.next/standalone/." "$work/web/"
  # Next.js puts server.js one folder deeper when it finds a lock file above web/.
  local server=$work/web
  [ -f "$server/server.js" ] || server=$work/web/web
  [ -f "$server/server.js" ] || stop "the web build has no standalone server"
  mkdir -p "$server/.next/static"
  cp -R "$root/web/.next/static/." "$server/.next/static/"
  cp -R "$root/web/public" "$server/"
  # Relative, because the folder gets its final name after this.
  local inside=web
  [ "$server" = "$work/web" ] || inside=web/web
  ln -s "$inside/server.js" "$work/server.js"
  mv "$work" "$target"
}

unit() { # <service> ; the text comes on standard input
  mkdir -p "$units"
  cat >"$units/$1"
}

make_units() {
  local node
  node=$(readlink -f "$(command -v "${NODE:-node}")")
  local limits="NoNewPrivileges=yes
UMask=0077
Restart=always
RestartSec=5"
  # Applied last, so it also removes what someone writes into app.env.
  local no_providers="UnsetEnvironment=EMAIL_PROVIDER SENDGRID_API_KEY AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY TWILIO_ACCOUNT_SID TWILIO_AUTH_TOKEN TWILIO_PHONE_NUMBER FACEBOOK_APP_ID FACEBOOK_APP_SECRET SHOPEE_PARTNER_ID SHOPEE_PARTNER_KEY TIKTOK_APP_ID TIKTOK_APP_SECRET GSC_CREDENTIALS_PATH GSC_SITE_URL"
  local address="postgresql://campaign@127.0.0.1:$db_port/campaign?sslmode=disable"
  unit "$name-db.service" <<TEXT
[Unit]
Description=Marketing platform: database (127.0.0.1:$db_port)

[Service]
ExecStart=$base/postgres/pginstall/bin/postgres -D $base/data -p $db_port -k $base/run -c listen_addresses=127.0.0.1 -c shared_buffers=64MB -c max_connections=60
ExecStartPost=/bin/sh -c 'for i in \$\$(seq 1 60); do $base/postgres/pginstall/bin/pg_isready -q -h 127.0.0.1 -p $db_port && exit 0; sleep 1; done; exit 1'
KillMode=mixed
KillSignal=SIGINT
TimeoutStopSec=60
MemoryMax=1G
$limits

[Install]
WantedBy=default.target
TEXT
  unit "$name-api-go.service" <<TEXT
[Unit]
Description=Marketing platform: Go API (127.0.0.1:$go_port)
Requires=$name-db.service
After=$name-db.service

[Service]
WorkingDirectory=$base/current
Environment=PATH=$base/postgres/pginstall/bin:/usr/bin:/bin
Environment=PGHOST=127.0.0.1 PGPORT=$db_port PGUSER=campaign PGDATABASE=campaign PGPASSFILE=$settings/pgpass
Environment=MIGRATIONS_DIR=$base/current/migrations
Environment=GIN_MODE=release
Environment=DATABASE_URL=$address FRONTEND_URL=http://127.0.0.1:$web_port
$no_providers
EnvironmentFile=$settings/app.env
ExecStartPre=/bin/sh $base/current/scripts/migrate.sh
# Given here and not as a setting, so that app.env cannot open the ports to other machines.
ExecStart=/usr/bin/env LISTEN_HOST=127.0.0.1 PORT=$go_port GRPC_PORT=$grpc_port $base/current/api
MemoryMax=512M
$limits

[Install]
WantedBy=default.target
TEXT
  unit "$name-api-python.service" <<TEXT
[Unit]
Description=Marketing platform: Python API (127.0.0.1:$python_port)
Requires=$name-db.service
After=$name-db.service $name-api-go.service

[Service]
WorkingDirectory=$base/current/api-python
Environment=PGPASSFILE=$settings/pgpass DATABASE_URL=$address
Environment=GO_API_URL=http://127.0.0.1:$go_port GRPC_SERVER_URL=127.0.0.1:$grpc_port
Environment=DEBUG=false LOG_LEVEL=info PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
$no_providers
EnvironmentFile=$settings/app.env
ExecStart=$base/current/venv/bin/python -m uvicorn app.main:app --host 127.0.0.1 --port $python_port
MemoryMax=768M
$limits

[Install]
WantedBy=default.target
TEXT
  unit "$name-web.service" <<TEXT
[Unit]
Description=Marketing platform: web site (http://127.0.0.1:$web_port)
After=$name-api-go.service $name-api-python.service

[Service]
WorkingDirectory=$base/current
Environment=NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=$web_port HOSTNAME=127.0.0.1
ExecStart=$node $base/current/server.js
# How Next.js ends when it is told to stop.
SuccessExitStatus=143
MemoryMax=512M
$limits

[Install]
WantedBy=default.target
TEXT
  # Before the nightly backup of the home folder (02:30), which carries the file to another machine.
  unit "$name-backup.service" <<TEXT
[Unit]
Description=Marketing platform: backup of the database
Requires=$name-db.service
After=$name-db.service

[Service]
Type=oneshot
ExecStart=/bin/bash $base/current/scripts/native.sh backup
NoNewPrivileges=yes
UMask=0077
TEXT
  unit "$name-backup.timer" <<TEXT
[Unit]
Description=Marketing platform: nightly backup

[Timer]
OnCalendar=*-*-* 01:50
Persistent=true

[Install]
WantedBy=timers.target
TEXT
  systemctl --user daemon-reload
}

backup() {
  database
  local file
  file=$(bash "$1/backup.sh" "$base/backups")
  echo "backup: $file"
  # Two weeks stay here; older ones are in the backup of the home folder.
  find "$base/backups" -maxdepth 1 -type f -name 'campaign-*.dump*' -mtime +14 -delete
}

check_backup() {
  database
  local newest scratch=campaign_check_$$ scripts=$1
  newest=$(find "$base/backups" -maxdepth 1 -name 'campaign-*.dump' | sort | tail -n 1)
  [ -n "$newest" ] || stop "there is no backup yet"
  createdb -T template0 "$scratch"
  # shellcheck disable=SC2064 # the name is wanted as it is now
  trap "dropdb --if-exists $scratch" EXIT
  PGDATABASE=$scratch bash "$scripts/restore.sh" "$newest" || stop "the backup could not be restored"
  local kept now result=0
  kept=$(PGDATABASE=$scratch bash "$scripts/row-counts.sh")
  now=$(bash "$scripts/row-counts.sh")
  dropdb "$scratch"
  trap - EXIT
  if [ "$kept" = "$now" ]; then echo "same number of rows in $(wc -l <<<"$now") tables"; else
    echo "rows differ (changes since the backup, or a problem):"
    diff <(echo "$kept") <(echo "$now") || true
    result=1
  fi
  return $result
}

# Every step is joined by && because set -e does not work inside a condition.
switch_to() { # <release folder>
  ln -sfn "$1" "$base/current" && make_units &&
    systemctl --user enable --quiet "${services[@]}" "$name-backup.timer" &&
    systemctl --user start "$name-backup.timer" && restart && wait_until_healthy
}

restart() { systemctl --user restart "$name-api-go" "$name-api-python" "$name-web"; }

install() {
  local root version target previous="" port
  root=$(dirname "$here")
  [ -z "$(git -C "$root" status --porcelain)" ] || stop "there are files or changes that are not committed"
  version=$(git -C "$root" rev-parse --short=12 HEAD)
  target=$base/releases/$version
  case $HOME in *[[:space:]]*) stop "the home folder has a space in its name; systemd would cut the paths there" ;; esac
  [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null)" = yes ] ||
    stop "services of this user end at logout, and so would the nightly backup. Run once: loginctl enable-linger"
  if [ ! -e "$base/current" ]; then
    for port in $web_port $go_port $grpc_port $python_port $db_port; do
      if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then stop "port $port is in use"; fi
    done
  fi
  case $(readlink -f "$(command -v "${NODE:-node}")") in
    "") stop "no node; set NODE" ;;
    *[[:space:]]*) stop "the folder of node has a space in its name; systemd would cut the path there" ;;
  esac
  mkdir -p "$base/run"
  exec 9>"$base/run/install.lock"
  flock -n 9 || stop "another install is running"
  make_settings
  make_database
  [ -d "$target" ] || build "$target"
  cp "$here/native.sh" "$target/scripts/native.sh"
  previous=$(readlink "$base/current" || true)
  # The database first: it may have been stopped, and the backup needs it.
  make_units
  systemctl --user start "$name-db"
  if [ -n "$previous" ]; then backup "$here/scripts"; fi
  database
  [ "$(PGDATABASE=postgres psql -X -A -t -c "SELECT count(*) FROM pg_database WHERE datname = 'campaign'")" = 1 ] ||
    createdb -T template0 campaign
  if switch_to "$target"; then
    echo "running: http://127.0.0.1:$web_port (version $version)"
    return
  fi
  if [ -z "$previous" ] || [ "$previous" = "$target" ]; then stop "it did not start; see: docker/native.sh logs"; fi
  switch_to "$previous" || stop "version $version did not start, and neither did the one before; see: docker/native.sh logs"
  stop "version $version did not start; the version before runs again"
}

status() {
  echo "version: $(basename "$(readlink "$base/current" || echo none)")"
  local service result=0
  for service in "${services[@]}" "$name-backup.timer"; do
    printf '%-32s %s\n' "$service" "$(systemctl --user is-active "$service" || true)"
  done
  if all_healthy; then echo "healthy: http://127.0.0.1:$web_port"; else echo "NOT healthy"; result=1; fi
  return $result
}

command=${1:-}
[ $# -eq 0 ] || shift
# The installed copy lies beside the other scripts, the one in the repository a folder above them.
scripts=$here/scripts
[ -d "$scripts" ] || scripts=$here
case $command in
  install) install ;;
  status) status ;;
  logs)
    if [ $# -gt 0 ]; then journalctl --user -n 200 -f -u "$name-$1"; else journalctl --user -n 200 -f -u "$name-*"; fi
    ;;
  admin) database; bash "$scripts/make-admin.sh" "$@" ;;
  backup) backup "$scripts" ;;
  check-backup) check_backup "$scripts" ;;
  counts) database; bash "$scripts/row-counts.sh" ;;
  start) systemctl --user start "${services[@]}" "$name-backup.timer"; wait_until_healthy || stop "it did not start"; status ;;
  stop) systemctl --user stop "$name-backup.timer" "$name-web" "$name-api-python" "$name-api-go" "$name-db" ;;
  *) usage; [ -z "$command" ] || exit 2 ;;
esac
