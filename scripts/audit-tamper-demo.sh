#!/usr/bin/env bash
# Shows that the audit chain notices a row changed behind the application's back.
# LOCAL DEV STACK ONLY (deploy/compose.dev.yml, `make dev`). It uses the database owner login (preflight/preflight in the
# dev compose), switches the append-only trigger off for one statement, edits a row, runs the verification, then puts the row
# back. The running application cannot do any of this: its login (preflight_app) may only INSERT and SELECT on audit_log.
# The live site has no tamper endpoint any more; this script is the demonstration.
set -euo pipefail
cd "$(dirname "$0")/.."
COMPOSE="docker compose -f deploy/compose.dev.yml --profile app"
PSQL="$COMPOSE exec -T postgres psql -v ON_ERROR_STOP=1 -U preflight -d preflight -At"
VERIFY="$COMPOSE exec -T app preflight audit-verify"

if ! $COMPOSE ps --status running --services 2>/dev/null | grep -qx app; then
  echo "The local app container is not running. Start it with: make dev" >&2
  exit 1
fi
if [ "$($PSQL -c "SELECT count(*) FROM audit_log")" -lt 3 ]; then
  echo "Fewer than three audit rows. Sign in and approve something (or seed) first." >&2
  exit 1
fi

seq=$($PSQL -c "SELECT seq FROM audit_log WHERE action='step.approved' ORDER BY seq DESC OFFSET 1 LIMIT 1")
seq=${seq:-$($PSQL -c "SELECT seq FROM audit_log ORDER BY seq DESC OFFSET 1 LIMIT 1")}
original=$($PSQL -c "SELECT summary FROM audit_log WHERE seq=$seq")

restore() {
  $PSQL -v orig="$original" -c "ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update" \
        -c "UPDATE audit_log SET summary = :'orig' WHERE seq = $seq" \
        -c "ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update" >/dev/null
}
trap restore EXIT

echo "1. Chain before:"
$VERIFY || { echo "The chain does not verify before we touch it. Stop." >&2; trap - EXIT; exit 1; }

echo "2. Editing entry $seq as the database owner, trigger switched off:"
$PSQL -c "ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update" \
      -c "UPDATE audit_log SET summary = summary || ' (edited by hand)' WHERE seq = $seq" \
      -c "ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update" >/dev/null

echo "3. Chain after (expected to fail at entry $seq):"
if $VERIFY; then
  echo "UNEXPECTED: the chain still verifies." >&2
  exit 1
fi

restore
trap - EXIT
echo "4. Row restored. Chain now:"
$VERIFY
echo "Done. Without AUDIT_HMAC_KEY the owner could also recompute every later hash; with it, they cannot."
