#!/usr/bin/env bash
# Upgrade an existing install (the release before the least-privilege roles) to this bundle.
# Run on the server from the unpacked bundle directory: it expects compose.yml, postgres/, keycloak/ and
# preflight-app-<tag>.tar.gz beside it, and a working /opt/preflight/.env from the old release.
#   DEPLOY_DIR=/opt/preflight ./upgrade-live.sh
# Downtime: Keycloak restart (sign-in unavailable about a minute; open sessions keep working) and the app
# restart (a few seconds). Postgres stays up, no volume is touched, nothing is deleted.
# Safe to re-run: every step is idempotent, a failed run can simply be started again.
set -euo pipefail

BUNDLE="$(cd "$(dirname "$0")" && pwd)"
[ -f "$BUNDLE/compose.yml" ] || BUNDLE="$(cd "$(dirname "$0")/../dist/handoff" && pwd)"
DEPLOY_DIR="${DEPLOY_DIR:-/opt/preflight}"
ENV_FILE="$DEPLOY_DIR/.env"
[ -f "$ENV_FILE" ] || { echo "missing $ENV_FILE" >&2; exit 1; }

IMAGE_TAR="$(ls "$BUNDLE"/preflight-app-*.tar.gz | head -n1)"
TAG="$(basename "$IMAGE_TAR" .tar.gz)"; TAG="${TAG#preflight-app-}"
say() { printf '\n== %s\n' "$*"; }
getenv() { grep -E "^$1=" "$ENV_FILE" | tail -n1 | cut -d= -f2- || true; }
setenv() { # setenv KEY VALUE: replace or append
  if grep -qE "^$1=" "$ENV_FILE"; then sed -i.bak -E "s|^$1=.*|$1=$2|" "$ENV_FILE" && rm -f "$ENV_FILE.bak"; else printf '%s=%s\n' "$1" "$2" >> "$ENV_FILE"; fi
}
need() { [ -n "$(getenv "$1")" ] || setenv "$1" "$(eval "$2")"; }
COMPOSE="docker compose --env-file $ENV_FILE -f $DEPLOY_DIR/compose.yml"
PGUSER_="$(getenv POSTGRES_USER)"; PGUSER_="${PGUSER_:-preflight}"; PGDB="$(getenv POSTGRES_DB)"; PGDB="${PGDB:-preflight}"

say "1/8 backup (pg_dump, custom format)"
mkdir -p "$DEPLOY_DIR/backups"
DUMP="$DEPLOY_DIR/backups/pre-upgrade-$(date +%F-%H%M).dump"
docker exec preflight-postgres pg_dump -U "$PGUSER_" -d "$PGDB" -Fc > "$DUMP"
[ -s "$DUMP" ] || { echo "empty dump, stopping" >&2; exit 1; }
docker exec -i preflight-postgres pg_restore -l < "$DUMP" >/dev/null && echo "dump ok: $DUMP"

say "2/8 files and image"
cp "$ENV_FILE" "$ENV_FILE.pre-upgrade"
cp "$BUNDLE/compose.yml" "$DEPLOY_DIR/compose.yml"
for d in keycloak grafana postgres caddy; do rm -rf "$DEPLOY_DIR/$d.new"; cp -R "$BUNDLE/$d" "$DEPLOY_DIR/$d.new"; rm -rf "$DEPLOY_DIR/$d"; mv "$DEPLOY_DIR/$d.new" "$DEPLOY_DIR/$d"; done
gunzip -c "$IMAGE_TAR" | docker load

say "3/8 new .env values (existing values are kept)"
need APP_DB_PASSWORD 'openssl rand -hex 24'
need KEYCLOAK_DB_PASSWORD 'openssl rand -hex 24'
need AUDIT_HMAC_KEY 'openssl rand -hex 32'
need MAILPIT_BASIC_AUTH 'echo reviewer:preflight-inbox'
# The keyed cutover: the first audit row written with the key. Rows before it are the old unkeyed chain; from it on every
# row must be keyed, which is what stops the whole log being rewritten as unkeyed. Recorded here, outside the database,
# once, and never overwritten (a re-run keeps it). A database with no keyed rows yet is keyed from the next row.
if [ -z "$(getenv AUDIT_KEYED_FROM_SEQ)" ]; then
  HASVER="$(docker exec preflight-postgres psql -U "$PGUSER_" -d "$PGDB" -Atc "SELECT count(*) FROM information_schema.columns WHERE table_name='audit_log' AND column_name='chain_version'")"
  if [ "$HASVER" = 1 ]; then
    CUT="$(docker exec preflight-postgres psql -U "$PGUSER_" -d "$PGDB" -Atc "SELECT COALESCE((SELECT min(seq) FROM audit_log WHERE chain_version = 2), (SELECT max(seq) + 1 FROM audit_log), 1)")"
  else
    CUT="$(docker exec preflight-postgres psql -U "$PGUSER_" -d "$PGDB" -Atc "SELECT COALESCE(max(seq) + 1, 1) FROM audit_log")"
  fi
  case "$CUT" in ''|*[!0-9]*) echo "could not work out the audit cutover: $CUT" >&2; exit 1;; esac
  setenv AUDIT_KEYED_FROM_SEQ "$CUT"
  echo "audit chain keyed from entry $CUT (AUDIT_KEYED_FROM_SEQ, recorded in .env)"
fi
setenv PREFLIGHT_TAG "$TAG"
chmod 600 "$ENV_FILE"
echo "AUDIT_HMAC_KEY is permanent: copy $ENV_FILE somewhere safe outside the database backups."

say "4/8 database roles (runs inside the running Postgres, no restart)"
docker exec -i -e POSTGRES_USER="$PGUSER_" -e POSTGRES_DB="$PGDB" \
  -e APP_DB_PASSWORD="$(getenv APP_DB_PASSWORD)" -e KEYCLOAK_DB_PASSWORD="$(getenv KEYCLOAK_DB_PASSWORD)" \
  preflight-postgres sh -s < "$DEPLOY_DIR/postgres/10-roles.sh"

say "5/8 Keycloak now logs in as the keycloak role (restart, about a minute)"
$COMPOSE up -d --no-deps keycloak
for i in $(seq 1 60); do
  [ "$(docker inspect -f '{{.State.Health.Status}}' preflight-keycloak 2>/dev/null)" = healthy ] && break
  sleep 5; [ "$i" = 60 ] && { echo "keycloak not healthy after 5 minutes" >&2; exit 1; }
done

say "6/8 live realm: direct access grants off, brute-force protection on"
# The realm file is only imported on an empty Keycloak database, so apply it to the running realm.
docker exec preflight-keycloak sh -c '
  K=/opt/keycloak/bin/kcadm.sh
  $K config credentials --server http://localhost:8080 --realm master --user "$KC_BOOTSTRAP_ADMIN_USERNAME" --password "$KC_BOOTSTRAP_ADMIN_PASSWORD" >/dev/null
  for c in preflight-web preflight-mcp; do
    id=$($K get clients -r preflight -q clientId=$c --fields id --format csv --noquotes)
    $K update clients/$id -r preflight -s directAccessGrantsEnabled=false
  done
  $K update realms/preflight -s bruteForceProtected=true -s permanentLockout=false -s failureFactor=10 \
    -s waitIncrementSeconds=60 -s maxFailureWaitSeconds=900 -s maxDeltaTimeSeconds=43200 \
    -s quickLoginCheckMilliSeconds=1000 -s minimumQuickLoginWaitSeconds=60'

say "7/8 app (migrations run as the owner, the app runs as preflight_app) and the other changed services"
# Version 1 must not serve beside version 2 on one database: stop the old app first (the site is down until ready).
$COMPOSE stop app
$COMPOSE up -d --no-deps app mailpit grafana lgtm nats
for i in $(seq 1 60); do
  docker exec preflight-app wget -qO- http://127.0.0.1:8080/readyz >/dev/null 2>&1 && break
  sleep 3; [ "$i" = 60 ] && { echo "app not ready; roll back: set PREFLIGHT_TAG in .env to the previous tag and run: $COMPOSE up -d --no-deps app" >&2; exit 1; }
done

say "8/8 checks"
docker exec preflight-app wget -qO- http://127.0.0.1:8080/version; echo
docker exec preflight-app preflight audit-verify | head -c 400 && echo "ok: the audit chain verifies (keyed from entry $(getenv AUDIT_KEYED_FROM_SEQ))" || { echo "FAIL: the audit chain does not verify" >&2; exit 1; }
OUT="$(docker exec preflight-postgres psql -U preflight_app -d "$PGDB" -c "UPDATE audit_log SET summary = summary WHERE false" 2>&1 || true)"
case "$OUT" in *"permission denied"*) echo "ok: the app role cannot UPDATE audit_log";; *) echo "FAIL: preflight_app can update audit_log: $OUT" >&2; exit 1;; esac
OUT="$(docker exec preflight-app wget -qS --post-data="grant_type=password&client_id=preflight-mcp&username=x&password=x" -O- http://preflight-keycloak:8080/realms/preflight/protocol/openid-connect/token 2>&1 || true)"
case "$OUT" in *unauthorized_client*|*"400 Bad"*) echo "ok: the password grant is refused";; *) echo "FAIL: password grant not refused: $OUT" >&2; exit 1;; esac
echo "Version 2: ask Finance to publish last month's exchange rate for each currency (Finance page). Until a currency has a month-end rate, requests in it cannot be submitted."
echo "Done. Postgres was not recreated: it picks up the new compose.yml on its next restart (data volume untouched)."
echo "Still to do by hand: Caddy snippet (auth host blocks /admin, mail host unchanged), then sign in and press Verify on the Audit screen."
echo "Rollback of the app only: set PREFLIGHT_TAG to the previous tag, $COMPOSE up -d --no-deps app. Database rollback: restore $DUMP (docs/runbook.md, Restore)."
