#!/usr/bin/env bash
# Give an account that already signed up the admin role, which email, SMS, ads and integrations need.
# The person signs out and in again: the role is part of the session.
# Usage: make-admin.sh <email>      Same settings as backup.sh.
set -euo pipefail
email=${1:?usage: make-admin.sh <email>}
: "${PGUSER:?}" "${PGDATABASE:?}"
read -ra run <<<"${PG_EXEC:-}"
changed=$("${run[@]}" psql -X -q -A -t -v ON_ERROR_STOP=1 -v email="$email" -U "$PGUSER" -d "$PGDATABASE" <<'SQL'
UPDATE users SET role = 'admin' WHERE email = :'email' AND is_active RETURNING 1;
SQL
)
[ "$changed" = 1 ] || { echo "make-admin: no active account with that email; sign up first" >&2; exit 1; }
echo "the account is an admin now; sign out and in again"
