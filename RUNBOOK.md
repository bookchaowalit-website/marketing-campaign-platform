# Release / Runbook (BD-039) — bookmarketing

**Date:** 2026-08-11  
**Tier:** A flagship  
**Status:** runbook for local build, run, health and rollback — fill env values only in private secrets store, never commit secrets.

## Build

```bash
npm ci                 # root: installs concurrently (used by `npm run dev`)
(cd web && npm ci)     # web app dependencies
npm run build          # Next.js production build of web/
make -C api-go build   # Go API binary -> api-go/bin/marketing-api-go
```

## Configure (names only)

| Variable class | Notes |
|---|---|
| Database URL | If backend present — never commit |
| JWT / SECRET_KEY | Backend auth — rotate if leaked |
| Public API base URL | Frontend `NEXT_PUBLIC_*` style |
| OAuth / third-party | Optional; leave disabled for demos |

Copy `api-go/.env.example`, `api-python/.env.example` and `web/.env.example`
to `.env` in the same folder and fill values locally. **Do not** commit `.env`.

## Run (local)

Root `package.json` scripts:

| Script | What it does |
|---|---|
| `npm run docker:up` | Starts only Postgres 15 (`docker/docker-compose.dev.yml`, port 5432) |
| `npm run docker:down` | Stops the dev database container |
| `npm run docker:full` | Builds and runs db + api-go + api-python + web (`docker/docker-compose.yml`) |
| `npm run dev` | Runs `dev:web`, `dev:go` and `dev:python` together (concurrently) |
| `npm run dev:web` | Next.js dev server on port 3000 |
| `npm run dev:go` | `make -C api-go run`: HTTP on `PORT` (default 8080), gRPC on `GRPC_PORT` (default 9090) |
| `npm run dev:python` | `make -C api-python run`: uvicorn on port 8081 |
| `npm run proto:generate` | Regenerates gRPC code in `packages/grpc-protos` |

Typical local flow:

```bash
npm ci && (cd web && npm ci)                       # JS dependencies
python3 -m venv api-python/.venv && . api-python/.venv/bin/activate
make -C api-python install                         # Python API dependencies (in the venv)
npm run docker:up                                  # database (see note below)
npm run dev                                        # web + Go API + Python API (venv active)
```

Database note: `npm run docker:up` initialises a **new** volume from
`docker/migrations/*.sql` (its own schema plus seed data). That schema differs
from `api-go/migrations`, so `make -C api-go migrate-up` on top of it fails
(e.g. migration 001 indexes `campaigns.user_id`, which that schema lacks). To
apply the Go migrations instead, start an empty Postgres without that init folder,
then migrate:

```bash
npm run docker:down
docker run -d --name marketing-saas-db-empty -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=marketing_saas \
  postgres:15-alpine
until docker exec marketing-saas-db-empty pg_isready -h 127.0.0.1 -U postgres; do sleep 1; done
make -C api-go migrate-up      # needs the golang-migrate CLI
```

## Health check

| Service | Check | Expected |
|---|---|---|
| api-go | `curl -fsS http://localhost:8080/health` | `{"status":"ok"}` |
| api-python | `curl -fsS http://localhost:8081/health` | `{"status":"ok","service":"python-api"}` |
| web | `curl -fsS -o /dev/null -w '%{http_code}' http://localhost:3000/` | `200` |
| db (`docker:up`) | `docker compose -f docker/docker-compose.dev.yml ps` | `db` shows `healthy` (`pg_isready`) |
| db (empty, `docker run`) | `docker exec marketing-saas-db-empty pg_isready -h 127.0.0.1 -U postgres` | `accepting connections` |

## Rollback

1. Roll back the app only and keep the existing database: redeploy the previous
   container image or git tag/commit (locally: `git checkout <previous-tag>`,
   then restart the apps with `npm run dev` against the same database).
   Do not use `npm run docker:full` for this: its `db` service mounts the
   volume at `/var/libgresql/data` (not Postgres's data folder), so it does not
   keep the data and starts on a fresh, re-initialised database.
2. Prefer rolling back the app only and leaving the schema in place (new
   migrations should stay backward-compatible). Undo a migration only when the
   old app cannot run on the new schema, and first:
   - read its `.down.sql`: many drop tables or columns and lose their data. For
     example `016_campaigns_organization_id.down.sql` drops
     `campaigns.organization_id`, losing every campaign's organization link;
   - back up the database (`pg_dump -Fc "$DATABASE_URL" > before-rollback.dump`).

   Then undo only the last one:
   `cd api-go && migrate -path migrations -database "$DATABASE_URL" down 1`.
   `make -C api-go migrate-down` reverts **all** migrations; do not use it on
   real data. `013_ppc_ads` and `014_sms_marketing` have no down file (one-way).
3. Re-run the health checks above: api-go, api-python, web and the one `db` row
   for the database in use (both use port 5432, so only one runs at a time).
   Each must return the expected result.

## Owner

Solo operator (bookchaowalit). No multi-person on-call.

## Non-claims

Not proof of production uptime. Nested work may still be dirty or unpushed.
