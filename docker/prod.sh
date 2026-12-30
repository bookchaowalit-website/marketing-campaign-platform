#!/usr/bin/env bash
# The production stack: docker/docker-compose.prod.yml with docker/prod.env. See RUNBOOK.md.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
env_file=${PROD_ENV_FILE:-$here/prod.env}

usage() {
  cat <<'TEXT'
usage: docker/prod.sh <command>
  check            check the env file
  build            build the images of the current commit
  up               migrate, start and wait until the site answers
  status           containers and their health
  logs [service]   follow the logs
  admin <email>    give an account that signed up the admin role
  backup [folder]  write a backup (default: backups/)
  restore <file>   restore into an empty database, before the first "up"
  counts           rows in every table
  down             stop; the data stays
Settings: PROD_ENV_FILE (default docker/prod.env), APP_VERSION (default: the current commit).
TEXT
}
stop() { echo "prod: $*" >&2; exit 1; }
value() { sed -n "s/^$1=//p" "$env_file" | tail -n 1; }

check() {
  [ -f "$env_file" ] || stop "$env_file does not exist. Copy docker/prod.env.example to it and fill in the required names."
  case $(ls -l "$env_file") in -???------*) ;; *) stop "other users can read $env_file. Run: chmod 600 $env_file" ;; esac
  local missing="" name
  for name in POSTGRES_PASSWORD JWT_SECRET FRONTEND_URL; do
    [ -n "$(value "$name")" ] || missing="$missing $name"
  done
  [ -z "$missing" ] || stop "missing in $env_file:$missing"
  # Letters and digits only: compose would read a $ or a quote in the file as something else.
  for name in POSTGRES_PASSWORD JWT_SECRET; do
    [[ $(value "$name") =~ ^[A-Za-z0-9]{32,}$ ]] || stop "$name needs 32 or more random letters and digits (openssl rand -hex 32)"
  done
  [[ $(value FRONTEND_URL) =~ ^https?://[^/]+$ ]] || stop "FRONTEND_URL must look like https://campaigns.example.com, without a path"
}

compose=(docker compose --env-file "$env_file" -f "$here/docker-compose.prod.yml")
export APP_VERSION=${APP_VERSION:-$(git -C "$here" rev-parse --short=12 HEAD 2>/dev/null || echo local)}
database() { PG_EXEC="${compose[*]} exec -T db" PGUSER=campaign PGDATABASE=campaign bash "$here/scripts/$1" "${@:2}"; }

wait_for_site() {
  local address
  address="http://$("${compose[@]}" port web 3000)"
  for _ in $(seq 1 60); do
    if curl -fsS -o /dev/null --max-time 5 "$address/api/health" 2>/dev/null; then
      echo "running: $address (version $APP_VERSION)"
      return
    fi
    sleep 2
  done
  "${compose[@]}" ps -a >&2
  stop "the site did not answer within two minutes"
}

command=${1:-}
[ $# -eq 0 ] || shift
case $command in
  check) check; echo "the env file is complete" ;;
  build) check; "${compose[@]}" build "$@" ;;
  # Never builds: starting an old version must not put today's code under its name.
  up) check; "${compose[@]}" up -d --no-build "$@"; wait_for_site ;;
  status) check; "${compose[@]}" ps -a ;;
  logs) check; "${compose[@]}" logs --tail 200 -f "$@" ;;
  admin) check; database make-admin.sh "$@" ;;
  backup) check; database backup.sh "${1:-$here/../backups}" ;;
  restore)
    [ $# -eq 1 ] || stop "usage: docker/prod.sh restore <file.dump>"
    check
    "${compose[@]}" up -d --no-build --wait db
    database restore.sh "$1"
    ;;
  counts) check; database row-counts.sh ;;
  down) check; "${compose[@]}" down "$@" ;;
  *) usage; [ -z "$command" ] || exit 2 ;;
esac
