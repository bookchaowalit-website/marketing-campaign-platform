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
npm run docker:up              # database
make -C api-go migrate-up      # apply Go migrations (needs the golang-migrate CLI)
npm run dev                    # web + Go API + Python API
```

## Health check

| Service | Check | Expected |
|---|---|---|
| api-go | `curl -fsS http://localhost:8080/health` | `{"status":"ok"}` |
| api-python | `curl -fsS http://localhost:8081/health` | `{"status":"ok","service":"python-api"}` |
| web | `curl -fsS -o /dev/null -w '%{http_code}' http://localhost:3000/` | `200` |
| db | `docker compose -f docker/docker-compose.dev.yml ps` | `db` shows `healthy` (`pg_isready`) |

## Rollback

1. Redeploy the previous container image or previous git tag/commit
   (locally: `git checkout <previous-tag>`, then `npm run docker:full`).
2. Undo only the last Go migration, and only if it has a `.down.sql`:
   `cd api-go && migrate -path migrations -database "$DATABASE_URL" down 1`.
   `make -C api-go migrate-down` reverts **all** migrations; do not use it on
   real data. `013_ppc_ads` and `014_sms_marketing` have no down file (one-way).
   Keep new migrations backward-compatible.
3. Re-run the health checks above; every one must return the expected result.

## Owner

Solo operator (bookchaowalit). No multi-person on-call.

## Non-claims

Not proof of production uptime. Nested work may still be dirty or unpushed.
