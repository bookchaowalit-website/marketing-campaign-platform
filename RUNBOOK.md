# Release / Runbook (BD-039) — bookmarketing

**Date:** 2026-08-11  
**Tier:** A flagship  
**Status:** runbook for local build, run, health and rollback — fill env values only in private secrets store, never commit secrets.

## Build

Needs Node.js 20.19 or newer on the 20 line, or 22.12 or newer (`@sentry/nextjs`), Go, and Docker for the database.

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

Copy `api-go/.env.example` and `web/.env.example` to `.env` in the same folder
and fill values locally. For `api-python` create `.env` with only the names that
`api-python/app/core/config.py` declares: its example file also lists names the
app does not declare, and the app refuses to start on those. **Do not** commit `.env`.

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

Typical local flow (web + Go API):

```bash
npm ci && (cd web && npm ci)   # JS dependencies
docker run -d --name marketing-saas-db-empty -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=marketing_saas \
  postgres:15-alpine \
  && timeout 30 sh -c 'until docker exec marketing-saas-db-empty pg_isready -h 127.0.0.1 -U postgres; do sleep 1; done' \
  && make -C api-go migrate-up  # needs the golang-migrate CLI
npm run dev:web                # one terminal
npm run dev:go                 # another terminal
```

The three steps are one command on purpose: the migrations run only when this new container started and answers,
so another Postgres on port 5432 is never changed. If the container name is taken (also after a failed first try), run
`docker start marketing-saas-db-empty`, wait until it answers and then run `make -C api-go migrate-up`. Use a local Docker,
not a remote context, and stop any other Postgres on port 5432 first: the migrations go to `localhost:5432` of this machine. If the database is not ready after 30 seconds, look at `docker logs marketing-saas-db-empty`;
port 5432 may be in use by the other database (`npm run docker:down` stops it).

Known gaps, so nobody loses time on them:

- **Use the empty database above, not `npm run docker:up`.** That one loads
  `docker/migrations/*.sql`, an older schema without `refresh_tokens` and
  `users.email_verified`, so sign-up and login fail on it even though the health
  checks pass. The Go migrations do not apply on top of it either.
- **The Python API does not start from a clean checkout.** It imports
  `app.grpc_client.*_pb2`, which is not in the repository, and
  `npm run proto:generate` makes other modules in another folder. `npm run dev`
  and `npm run docker:full` include it, so they do not come up whole.

## Health check

| Service | Check | Expected |
|---|---|---|
| api-go | `curl -fsS http://localhost:8080/health` | `{"status":"ok"}` |
| api-python (see Known gaps) | `curl -fsS http://localhost:8081/health` | `{"status":"ok","service":"python-api"}` |
| web | `curl -fsS -o /dev/null -w '%{http_code}' http://localhost:3000/` | `200` |
| db (`docker:up`) | `docker compose -f docker/docker-compose.dev.yml ps` | `db` shows `healthy` (`pg_isready`) |
| db (empty, `docker run`) | `docker exec marketing-saas-db-empty pg_isready -h 127.0.0.1 -U postgres` | `accepting connections` |

## Rollback

**Never roll back to a version before `017_tenant_isolation` (commit `1a95dc6`) when the database holds real
data.** That older code does not check which organization a record belongs to, so one customer could read and change
another customer's records. No health check shows this. Fix forward instead, or keep the app stopped until a fix is
ready. To test a version: `git merge-base --is-ancestor 1a95dc6 <previous-tag> && echo allowed`; go on only when it
prints `allowed`.

1. Undo a migration only when the old app cannot run on the new schema; new
   migrations should stay backward-compatible, so this step is usually skipped.
   Do it **before** step 2, while the current release is still checked out: the
   previous tag does not have the new migration's files, and `migrate` needs them.
   - Stop the apps first.
   - Read its `.down.sql`: many drop tables or columns and lose their data. For
     example `016_campaigns_organization_id.down.sql` drops
     `campaigns.organization_id`, losing every campaign's organization link.
     `013_ppc_ads` and `014_sms_marketing` have no down file (one-way).
   - The `.env` files do not set your shell. Set `DATABASE_URL` in the shell and
     check that it names the database you mean:
     `psql "${DATABASE_URL:?not set}" -c 'select current_database(), inet_server_addr()'`
   - Read the newest migration of the previous tag; its number is `TARGET` below
     (for `016_...` it is `16`):
     `git ls-tree -r --name-only <previous-tag> -- api-go/migrations | grep up.sql | sort | tail -1`
   - Read what the database has: `(cd api-go && migrate -path migrations -database "$DATABASE_URL" version)`.
     Go on only when that number is higher than `TARGET` and not marked `dirty`;
     when it is the same or lower there is nothing to undo. Stop if a migration
     between the two has no down file.
   - Back up to a new file and, only when that worked, undo them:

     ```bash
     (umask 077 && pg_dump -Fc -f ~/before-rollback-"$(date +%Y%m%d-%H%M%S)".dump "${DATABASE_URL:?not set}") \
       && (cd api-go && migrate -path migrations -database "$DATABASE_URL" goto "${TARGET:?not set}")
     ```

   `make -C api-go migrate-down` reverts **all** migrations; do not use it on
   real data.
2. Roll back the app and keep the existing database: redeploy the previous
   container image or git tag/commit (locally: `git checkout <previous-tag>`,
   `npm ci && (cd web && npm ci)`, then start web and api-go again against the same database).
   Do not use `npm run docker:full` for this: its `db` service mounts the
   volume at `/var/libgresql/data` (not Postgres's data folder), so it does not
   keep the data and starts on a fresh, re-initialised database.
3. Re-run the health checks above for web, api-go and the database in use.
   Each must return the expected result. They do not read any table, so also log in
   once on the web app with a test account and, for each table changed since the previous tag
   that still exists, write one record through the web app or the API that owns it, with that API
   running: a column that the old version does not know fails only on a write.

## Owner

Solo operator (bookchaowalit). No multi-person on-call.

## Non-claims

Not proof of production uptime. Nested work may still be dirty or unpushed.
