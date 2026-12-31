# Runbook: marketing campaign platform

The web site, the Go API, the Python API and PostgreSQL on one machine with Docker Compose. There is
no production host yet, and nothing in this repository deploys.

## What has been tried (2026-12-31)

| Part | Tried |
|---|---|
| Both APIs, the built web server and PostgreSQL 16 together, without Docker (`e2e/run.sh`) | Yes, all browser tests passed |
| Migrations from an empty database, twice, two at once, and a failing one | Yes |
| Backup, restore, refusal of a damaged file and of a database with data | Yes, with the scripts on PostgreSQL |
| `docker/prod.sh check` and the messages for missing values | Yes |
| Compose file and workflow syntax | Yes, parsed without Docker |
| **Building the images and starting the containers** | **Not tried.** The CI job `production stack` does it |
| Commands marked "not tried" below | Not tried |

## Set up

Needs Docker with Compose v2, git, bash, curl and openssl.

```bash
cp docker/prod.env.example docker/prod.env   # git-ignored
chmod 600 docker/prod.env
docker/prod.sh check                         # says what is missing
```

| Name | Needed | What it is |
|---|---|---|
| `POSTGRES_PASSWORD` | yes | `openssl rand -hex 32`. Used when the database is first created; changing it later also needs `ALTER ROLE` |
| `JWT_SECRET` | yes | `openssl rand -hex 32`. Changing it signs everyone out |
| `UNSUBSCRIBE_SIGNING_KEY` | advised | `openssl rand -hex 32`. Signs the unsubscribe links. Without it, changing `JWT_SECRET` breaks the links in sent mail |
| `FRONTEND_URL` | yes | The address people open, for links in mail |
| `WEB_PORT` | no | Port on this machine, 3000 if empty |
| `EMAIL_PROVIDER`, `EMAIL_FROM_ADDRESS`, `EMAIL_FROM_NAME` | no | `sendgrid` or `ses`. Without it campaigns are refused, and links to reset a password are only in the `api-go` log |
| `SENDGRID_API_KEY` / `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | with that provider | |
| `TWILIO_*`, `FACEBOOK_APP_*` | no | Other services; empty means off |
| `SHOPEE_PARTNER_ID`, `SHOPEE_PARTNER_KEY`, `SHOPEE_REDIRECT_URL` | no | Shopee affiliate account; off without ID and key (not tried) |
| `TIKTOK_APP_ID`, `TIKTOK_APP_SECRET`, `TIKTOK_REDIRECT_URL` | no | TikTok Shop affiliate account; off without ID and secret (not tried) |

| Name | Needed | What it is |
|---|---|---|
| `GSC_CREDENTIALS_PATH` | no | Full path on this machine to the key file (JSON) of a Google service account that may read the site in Search Console. The file must be readable by user 10001 of the `api-python` container and is mounted read-only. Empty: the source is off (not tried) |
| `GSC_SITE_URL` | with it | The property as Search Console names it, such as `https://example.com/` or `sc-domain:example.com`. Only this site can be read, and only by accounts with the admin role |

Budgets are kept in the currency of the organization, USD at sign-up. Another one is set once, before
the first spend (not tried): `UPDATE organizations SET currency = 'THB' WHERE id = '...'`.

Ahrefs and Semrush are not available yet and the production file passes no keys for them: the
Ahrefs adapter calls the retired API v2 and the Semrush adapter sends wrong parameters. Lines for
them in `prod.env` do nothing.

## Start, stop, health (not tried)

```bash
docker/prod.sh build     # images named after the current commit
docker/prod.sh up        # migrates, starts, waits until the site answers
docker/prod.sh status
docker/prod.sh logs api-go
docker/prod.sh down      # the data stays in the volume marketing-campaign_db_data
```

- Only the web site is published, on `127.0.0.1`. Put a proxy with TLS in front of it. The database
  and the APIs have no port on the machine.
- `migrate` runs first and exits with 0. If it fails the APIs do not start: read
  `docker/prod.sh logs migrate`. A failed migration leaves nothing behind; correct it and start again.
- A mail campaign in which some mails went out and some were refused is `sent`; the refused ones are
  errors on the send records. A mail that may or may not have left (the connection dropped) is never
  sent again and is not counted as sent.
- Health: `curl -fsS http://127.0.0.1:3000/api/health`. It says that the web
  server runs. `/health` of both APIs answers 503 when the database does not (`docker/prod.sh status`).
- Sign-in is limited per address (10 a minute) and per account (10 in five minutes). The proxy in front
  must write the caller's address into `X-Forwarded-For`, last; Caddy and nginx's
  `$proxy_add_x_forwarded_for` do. With a CDN before it, set the header to the visitor address that the
  CDN gives instead: otherwise all visitors of one CDN machine share a limit.
- Every SMS ends with `Stop: <FRONTEND_URL>/stop/<code>`, about 40 characters and the length of the
  address: it can make a message count as one more part. Nothing is sent without a public address.
  Replies such as STOP are not read here; Twilio handles those by itself where it offers that.
- An SMS campaign that ended without a confirmed message says so in its notice and on the SMS page.
- Never add `--volumes` to `down`: it deletes the database.

## First user

1. Open the site and sign up. This makes the account and its organization.
2. Email, SMS, ads and integrations need the admin role, which sign-up never gives:
   `docker/prod.sh admin you@example.com` (not tried in Docker; the script itself was).
3. Sign out and in again. The role is part of the session.

This role counts in the whole installation, not in one organization. Give it only to people you trust.
The account `admin@marketing.com` that the first migration adds is switched off by migration 018.

## Backup and restore

```bash
docker/prod.sh backup /safe/place       # writes <name>.dump and <name>.dump.sha256
```

Copy both files to another machine. There is no schedule; add one with cron or a systemd timer. The
files hold personal data and are readable only by the user who made them.

Restore works only into an empty database and never replaces data. On a new machine, before the first
`up` (not tried in Docker; the scripts were tried on PostgreSQL directly):

```bash
docker/prod.sh build
docker/prod.sh restore /safe/place/<name>.dump   # starts only the database
docker/prod.sh counts                            # rows in every table, to compare
docker/prod.sh up
```

On a machine that already has data, move the old volume aside first; the script refuses otherwise.

## Update (not tried)

```bash
docker/prod.sh backup /safe/place
git pull
docker/prod.sh build
docker/prod.sh up
```

The site is away for a short time while the containers are replaced.

## Roll back (not tried)

The images of earlier commits stay on the machine until you remove them.

```bash
docker image ls marketing-campaign-web            # versions that are still here
APP_VERSION=<12 characters of the commit> docker/prod.sh up
```

**Never go back to a version before migration `017_tenant_isolation` (commit `1a95dc6`) when the database holds
real data.** That code does not check which organization a record belongs to, and no health check shows it.
`git merge-base --is-ancestor 1a95dc6 <commit> && echo allowed` tells whether a version may run.

Migrations are not undone: the old program then runs on the newer tables. If it cannot, restore the
backup from before the update into an empty database. What was entered since then is lost.

## Without Docker, for one machine

`docker/native.sh` installs the platform as systemd user services on a Linux machine that has no Docker,
for use on that machine only. Everything listens on `127.0.0.1`. The programs get no mail, SMS, ad or
shop provider, so this installation cannot send anything to anyone, and people cannot open links in it.

```bash
loginctl enable-linger          # once: the services keep running after you log out
docker/native.sh install        # build this commit, back up, switch, start; goes back if it does not start
docker/native.sh status
docker/native.sh admin you@example.com
docker/native.sh backup         # a timer does it every night at 01:50
docker/native.sh check-backup   # restores the newest backup into a scratch database and compares the row counts
```

- Site: `http://127.0.0.1:3400`. From another machine: `ssh -N -L 3400:127.0.0.1:3400 <machine>`, then the same address.
- Data, versions and backups: `~/.local/share/marketing-platform`. Keys, made at the first install:
  `~/.config/marketing-platform`, readable only by the user.
- Update: `git pull`, then `install`. Older versions stay in `releases/`; remove them by hand. Migrations
  are not undone when it goes back to the version before.
- Backups older than two weeks are deleted. Copy the folder `backups/` to another machine.
- Remove: `docker/native.sh stop`, then `systemctl --user disable` the `marketing-platform-*` units. The data stays.

## End-to-end tests

```bash
e2e/run.sh             # without Docker; its first lines say what it needs
e2e/run.sh --compose   # the production compose file under the project name campaign-e2e (not tried here)
```

It starts everything with random secrets, runs the tests at 1280 and 375 px, proves a backup round
trip and stops everything. A console error, a 5xx answer or a page wider than the screen fails a test.
Results: `e2e/screenshots/`, `e2e/playwright-report/` and `e2e/test-results/`, all git-ignored.

## The other compose files

`docker/docker-compose.dev.yml` is only a database for development. `docker/docker-compose.yml` is the
older full stack with sample data and does not match the current migrations; do not use it for real data.
