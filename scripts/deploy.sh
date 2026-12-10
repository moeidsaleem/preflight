#!/usr/bin/env bash
# Build the image and assemble the handoff bundle for the server owner. Does NOT touch any server.
# Output: dist/handoff/{preflight-app-<tag>.tar.gz, compose.yml, .env.example, keycloak/, grafana/, postgres/, caddy/, HANDOFF.md, SHA256SUMS}
set -euo pipefail
cd "$(dirname "$0")/.."
TAG="${TAG:-$(git rev-parse --short HEAD)}"
case "$TAG" in latest|dev|"") echo "TAG must be a commit SHA, never latest/dev" >&2; exit 1;; esac
OUT=dist/handoff
rm -rf "$OUT"; mkdir -p "$OUT"

node scripts/gen-realm.mjs >/dev/null
node scripts/gen-dashboards.mjs >/dev/null

PLATFORM="${PLATFORM:-linux/amd64}"   # Maximus is x86_64; PLATFORM=linux/arm64 for an ARM host
docker buildx build --load --platform "$PLATFORM" -f deploy/Dockerfile -t "preflight-app:$TAG" \
  --build-arg VERSION="$TAG" --build-arg COMMIT="$(git rev-parse HEAD)" --build-arg BUILT_AT="$(date -u +%FT%TZ)" .
docker save "preflight-app:$TAG" | gzip -9 > "$OUT/preflight-app-$TAG.tar.gz"

cp deploy/compose.yml "$OUT/compose.yml"
cp deploy/.env.example "$OUT/.env.example"
cp scripts/upgrade-live.sh "$OUT/upgrade-live.sh"
cp -R deploy/keycloak deploy/grafana deploy/postgres deploy/caddy "$OUT/"
mkdir -p "$OUT/docs"; cp docs/runbook.md docs/slo.md "$OUT/docs/" 2>/dev/null || true

cat > "$OUT/HANDOFF.md" <<EOF
# Preflight handoff for the server owner ($TAG)

Everything lands in /opt/preflight (compose project name \`preflight\`, never \`down -v\`).

**Existing install (the live site): run the script and stop reading.** From the unpacked bundle: \`DEPLOY_DIR=/opt/preflight ./upgrade-live.sh\`. It backs up with pg_dump, loads the image, adds the new .env values (APP_DB_PASSWORD, KEYCLOAK_DB_PASSWORD, AUDIT_HMAC_KEY, AUDIT_KEYED_FROM_SEQ worked out from the database once, MAILPIT_BASIC_AUTH, PREFLIGHT_TAG=$TAG), creates the database roles inside the running Postgres, restarts Keycloak (about a minute without sign-in), switches off direct access grants and turns on brute-force protection in the live realm, then stops the old app and starts the new one (never run two versions side by side on one database). Postgres is not restarted, no volume is touched. Afterwards do step 7 (Caddy) and step 9, and ask Finance to publish last month's exchange rates. Details and rollback: docs/runbook.md, "Upgrading".

**Fresh install**:

1. Networks (create once): \`atrix-web\`, \`preflight_internal\` (10.97.0.0/24).
2. Copy the bundle: \`scp -r dist/handoff/* <host>:/opt/preflight/\` (compose.yml, keycloak/, grafana/, postgres/, caddy/).
3. Secrets: \`cp .env.example .env && chmod 600 .env\`, fill POSTGRES_PASSWORD, APP_DB_PASSWORD and KEYCLOAK_DB_PASSWORD (two different passwords, openssl rand -hex 24), AUDIT_HMAC_KEY (openssl rand -hex 32; keep it, never rotate), KEYCLOAK_ADMIN_PASSWORD,
   GRAFANA_ADMIN_PASSWORD, MAILPIT_BASIC_AUTH (user:password; the example value is the demo login in docs/demo.md), SESSION_SECRET (openssl rand -hex 32), SCIM_TOKEN (openssl rand -hex 24). ANTHROPIC_API_KEY optional.
4. Load the image: \`gunzip -c preflight-app-$TAG.tar.gz | docker load\` then set \`PREFLIGHT_TAG=$TAG\` in .env (required: compose refuses to start without it, and there is no latest tag).
5. Start: \`cd /opt/preflight && docker compose --env-file .env -f compose.yml up -d\` (first start creates the database roles, imports the Keycloak realm; allow ~90 s).
6. Seed the demo data once: \`docker exec preflight-app preflight seed\` (if the binary has no seed subcommand: \`docker run --rm --network preflight_internal -e DATABASE_URL=... preflight-app:$TAG preflight-seed\`; see docs/runbook.md).
7. Caddy: add the four hosts from caddy/Caddyfile.snippet (preflight, auth.preflight, mail.preflight, grafana.preflight .atrix.dev) and reload. auth.preflight blocks /admin and /realms/master (404); use an SSH tunnel for the Keycloak admin console.
8. Nightly backup cron (as root): see docs/runbook.md "Backups" (pg_dump inside preflight-postgres into /opt/preflight/backups).
9. Verify: \`curl -fsS https://preflight.atrix.dev/livez\`, \`/readyz\`, \`/version\`; sign in at https://preflight.atrix.dev as nadia.frost / preflight. The inbox at https://mail.preflight.atrix.dev must answer 401 without MAILPIT_BASIC_AUTH credentials, and https://auth.preflight.atrix.dev/admin must answer 404.
Memory limits are set in compose.yml (app 256m, postgres 512m, nats 128m, keycloak 768m, mailpit 64m, lgtm 1536m, grafana 256m).
EOF
( cd "$OUT" && find . -type f ! -name SHA256SUMS -print0 | xargs -0 shasum -a 256 > SHA256SUMS )
du -sh "$OUT"; ls -la "$OUT"
