# Runbook

Procedures for the live host. Everything lives in `/opt/preflight` with compose project name `preflight`. Never run `docker compose down -v`: the named volumes hold Postgres, NATS streams, Keycloak users, Grafana and the telemetry store.

All commands assume `cd /opt/preflight` and `export COMPOSE="docker compose --env-file .env -f compose.yml"`.

## Start, stop, status

```bash
$COMPOSE up -d                 # start or apply changes; safe to repeat
$COMPOSE ps                    # health of every container
$COMPOSE stop app              # stop only the app (users see a 502 until it is back)
$COMPOSE restart app
$COMPOSE stop                  # stop everything, keep data
```

Order of dependencies: postgres and nats first, then keycloak, then the app. Keycloak needs about 90 seconds on first start while it imports the realm.

Quick checks: `curl -fsS https://preflight.atrix.dev/livez`, `/readyz` (database and bus), `/version` (build, AI on or off, bus mode).

## Logs

```bash
docker logs -f --tail=200 preflight-app          # JSON lines: trace_id, request_id, actor_id, route, status
docker logs --since=15m preflight-keycloak
docker logs preflight-postgres | tail -50
```

Application logs are also in Grafana (Explore, Loki, `{service_name="preflight-app"}`). A log line carries `trace_id`; the derived field opens the trace in Tempo. Logs are operational only. The audit trail is the `audit_log` table (hash-chained) and is verified from the Audit screen or `GET /api/v1/audit/verify`.

## Backups

A nightly `pg_dump` runs inside the Postgres container and writes into `/opt/preflight/backups`. The cron entry (root) is:

```cron
15 2 * * * mkdir -p /opt/preflight/backups && docker exec preflight-postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > /opt/preflight/backups/preflight-$(date +\%F).dump && find /opt/preflight/backups -name '*.dump' -mtime +14 -delete
```

It reads `POSTGRES_USER` and `POSTGRES_DB` from the container environment, which is why both are set on the service. Uploaded quotes and invoices live in the `preflight_storage` volume; copy it with the dump:

```bash
docker run --rm -v preflight_storage:/data -v /opt/preflight/backups:/out alpine tar czf /out/storage-$(date +%F).tgz -C /data .
```

## Restore

1. Stop writers: `$COMPOSE stop app keycloak` (both hold connections to the database).
2. Restore into a fresh database (keeps the old one for comparison):

   ```bash
   docker exec preflight-postgres psql -U preflight -d postgres -c 'CREATE DATABASE preflight_restore'
   docker exec -i preflight-postgres pg_restore -U preflight -d preflight_restore --no-owner < /opt/preflight/backups/preflight-YYYY-MM-DD.dump
   ```

3. Swap: rename `preflight` to `preflight_old`, `preflight_restore` to `preflight` (`ALTER DATABASE ... RENAME TO ...`, connect to `postgres` first, no active sessions).
4. Close the database again. A newly created database lets every role connect, and a dump does not carry that setting; `10-roles.sh` revokes it, grants only the app and Keycloak, and gives Keycloak its tables back. It is safe to repeat:

   ```bash
   envval() { grep -E "^$1=" /opt/preflight/.env | tail -n1 | cut -d= -f2-; }
   docker exec -i -e POSTGRES_USER=preflight -e POSTGRES_DB=preflight \
     -e APP_DB_PASSWORD="$(envval APP_DB_PASSWORD)" -e KEYCLOAK_DB_PASSWORD="$(envval KEYCLOAK_DB_PASSWORD)" \
     preflight-postgres sh -s < /opt/preflight/postgres/10-roles.sh
   docker exec preflight-postgres psql -U preflight -d postgres -Atc "SELECT datacl FROM pg_database WHERE datname='preflight'"
   ```

   The last line must list `preflight_app=c` and `keycloak=c` and no entry that starts with `=` (that would be every role).

5. Start Keycloak and the app, sign in as `elena.petrova`, open Audit, press Verify. The chain must verify. Then drop `preflight_old` once everyone agrees.
6. Restore storage if needed: `docker run --rm -v preflight_storage:/data -v /opt/preflight/backups:/in alpine tar xzf /in/storage-YYYY-MM-DD.tgz -C /data`.

Run the drill once before go-live and note the date at the bottom of this file.

## Database roles

Three database logins, so a stolen application credential cannot rewrite history:

| Login | Used by | Can do |
|---|---|---|
| `preflight` (owner, `POSTGRES_USER`) | migrations only, via `MIGRATE_DATABASE_URL`; also backups and admin work | everything |
| `preflight_app` | the app (`DATABASE_URL`) | read and write the tables; on `audit_log` only INSERT and SELECT (UPDATE, DELETE and TRUNCATE are revoked, and the append-only trigger stays) |
| `keycloak` | Keycloak (`KC_DB_USERNAME`) | owns the `keycloak` schema; no privileges on the app's tables |

`postgres/10-roles.sh` creates the roles and the `keycloak` schema on the first start of an empty volume. The grants on the app's tables come from migration `00401`, which the app applies as the owner at start.

On the existing volume (first deploy of this change), once, with `APP_DB_PASSWORD` and `KEYCLOAK_DB_PASSWORD` already in `.env`:

```bash
$COMPOSE up -d postgres        # recreates the container with the two new variables and the script mounted
docker exec preflight-postgres sh /docker-entrypoint-initdb.d/10-roles.sh   # idempotent
$COMPOSE up -d keycloak app    # keycloak now logs in as `keycloak`, the app migrates as the owner and runs as `preflight_app`
```

Check: `docker exec preflight-postgres psql -U preflight_app -d preflight -c "UPDATE audit_log SET summary = summary WHERE false"` must answer `permission denied for table audit_log`.

The realm file is only imported when the realm does not exist yet, so on the running Keycloak the password grant on `preflight-mcp` (now off in `realm-preflight.json`) has to be switched off by hand once: Clients, `preflight-mcp`, Capability config, untick "Direct access grants", Save.

Keycloak data stays in the same database (`keycloak` schema), so one dump still covers both.

## Audit chain key and anchors

New audit rows are chained with HMAC-SHA256 under `AUDIT_HMAC_KEY` (`chain_version` 2). Rows from before the key existed stay version 1 (plain SHA-256); the first keyed row covers the last legacy hash. The app refuses to start without the key unless `DEMO_MODE` is on.

- **Keyed cutover, held outside the database.** `AUDIT_KEYED_FROM_SEQ` is the first sequence number that must be keyed (1 on a fresh install). Verify refuses any version 1 row at or after it, so someone with the owner login cannot rewrite the whole log as the old unkeyed chain. `upgrade-live.sh` sets it once, in `.env`, to the sequence of the first keyed row already in the database (or the next row if there is none) and never overwrites it. The value is also written into every anchor, and a mismatch between `.env` and the anchor file fails verification. If the variable is missing on a database that has version 1 rows, verification fails (loudly) rather than guessing.
- **Anchors outside the database.** Every 24 hours (and at start) the app appends the head (sequence, hash, chain version, cutover, time) to `AUDIT_ANCHOR_FILE`, `/data/anchors/audit-anchors.jsonl` on the `anchors` volume, signed with the audit key, and logs it (`{"msg":"audit anchor",...}`, also the gauge `preflight_audit_anchor_seq{head_hash}` on the Grafana overview). Verify compares the chain with every anchor in the file: an anchored entry that is gone or has another hash fails, and so does an edited or unsigned line. Copy the file off the host now and then (`docker run --rm -v preflight_anchors:/a alpine cat /a/audit-anchors.jsonl`); a deleted file removes the evidence it held, so the Loki log is the second copy.
- Keep `AUDIT_HMAC_KEY` outside the database and outside database backups. Losing it makes the keyed rows unverifiable; changing it makes verification fail at the first keyed row. There is no rotation procedure other than a new chain version, so treat it as permanent.
- Tamper detection can be shown on a local stack with `scripts/audit-tamper-demo.sh`. It needs the owner credential and refuses to run against anything but the local dev stack.

## Rotating secrets

Edit `/opt/preflight/.env`, then recreate only the affected containers (`$COMPOSE up -d <service>`).

| Secret | Effect and steps |
|---|---|
| `SESSION_SECRET` | Signs the session cookie and email tokens. Rotating signs everyone out and invalidates unread email links. `openssl rand -hex 32`, `$COMPOSE up -d app`. |
| `SCIM_TOKEN` | Update the bearer in the identity provider at the same time. `openssl rand -hex 24`. |
| `POSTGRES_PASSWORD` | `ALTER ROLE preflight PASSWORD '...'` inside Postgres first, then change `.env`, then `up -d app` (the app uses it for migrations). |
| `APP_DB_PASSWORD`, `KEYCLOAK_DB_PASSWORD` | Change `.env`, re-run `docker exec preflight-postgres sh /docker-entrypoint-initdb.d/10-roles.sh` (it sets the new password; the container needs `$COMPOSE up -d postgres` first so it sees the new value), then `up -d app keycloak`. |
| `AUDIT_HMAC_KEY` | Do not rotate. See "Audit chain key and anchors". |
| `KEYCLOAK_ADMIN_PASSWORD` | Used only for the first bootstrap; change it in the admin console, then update `.env`. |
| `GRAFANA_ADMIN_PASSWORD` | `up -d grafana`. The login form is disabled; the password is only for provisioning. |
| `ANTHROPIC_API_KEY` | Empty value switches AI prefill and invoice matching off cleanly. `up -d app`. |

Demo user passwords (`preflight`) live in the realm import. To change them, edit `docs/demo-users.csv` or `DEMO_PASSWORD`, run `make realm`, and re-import (new realm file is only read on an empty Keycloak database; otherwise change them in the admin console).

## AI read caps

AI reads of quotes and invoices are capped per UTC day: `AI_READS_PER_USER_PER_DAY` (default 20) and `AI_READS_GLOBAL_PER_DAY` (default 200). Over a cap the API answers `429` with `Retry-After`; the web app tells the person in one sentence and they carry on by hand. Design and counting rules: docs/ai.md.

**See usage today** (UTC day):

```sh
docker exec preflight-postgres psql -U preflight -c "SELECT scope, reads FROM ai_read_usage WHERE day = (now() AT TIME ZONE 'UTC')::date ORDER BY reads DESC"
docker exec preflight-postgres psql -U preflight -c "SELECT u.display_name, h.scope, h.hits FROM ai_read_cap_hits h JOIN users u ON u.id = h.actor_id WHERE h.day = (now() AT TIME ZONE 'UTC')::date"
```

`scope` is `global` or `user:<id>`. Each person's first refusal of a day is in the audit log as `ai.read_cap_hit`.

**Raise a cap** (takes effect on restart; no data changes): set `AI_READS_PER_USER_PER_DAY` and/or `AI_READS_GLOBAL_PER_DAY` in `/opt/preflight/.env`, then `$COMPOSE up -d app`. Today's counts stay; the new limit applies to them.

**Reset a cap now** (for example after a demo or a mistaken bulk upload). Counters are plain rows; deleting today's row gives a fresh count:

```sh
# one person
docker exec preflight-postgres psql -U preflight -c "DELETE FROM ai_read_usage WHERE scope = 'user:<user-uuid>' AND day = (now() AT TIME ZONE 'UTC')::date"
# everyone's shared count
docker exec preflight-postgres psql -U preflight -c "DELETE FROM ai_read_usage WHERE scope = 'global' AND day = (now() AT TIME ZONE 'UTC')::date"
```

This does not touch `ai_read_events` (retry protection) or the audit log, so a request retried with the same Idempotency-Key is still not counted twice and the refusal stays on record. Record why in the incident notes. Old rows are harmless and may be deleted after 90 days.

**What the person sees:** the quote upload in the wizard shows "Daily reading limit reached" with the sentence "You have used your 20 AI readings for today. Reading starts again at 00:00 UTC, in about 15 h. Until then, enter the details by hand." and the request can still be completed. On Finance, uploading an invoice shows the same message as an error notice and the invoice is not stored. When the shared cap is used up, the sentence says everyone together has used today's readings.

**Alerts:** there is no alert rule. Watch `preflight_ai_cap_hits_total{scope}` (a rising `global` count means raise the cap or find the heavy user) and `preflight_ai_reads_total` against the spend you expect.

## Dead letters

Events that fail after their retries land in the dead-letter stream and are listed in Admin, Dead letters (`GET /api/v1/admin/dead-letters`). To replay:

1. Fix the cause first (Mailpit down, a bad webhook URL). Watch `preflight_notifications_failed_total` and `preflight_dead_letters` on the business dashboard.
2. Admin screen: select the entry, Replay (`POST /api/v1/admin/dead-letters/{id}/replay`). Consumers are idempotent (`processed_events`), so replaying twice sends one notification.
3. If the outbox itself is stuck (alert "Outbox lag above 2 minutes"): `curl https://preflight.atrix.dev/readyz`, check NATS (`docker logs preflight-nats`), restart the app. The relay resumes from the oldest unpublished outbox row.

To rebuild dashboards from the event log: Admin, Projections, Rebuild (`POST /api/v1/admin/projections/rebuild`).

## Upgrading

Every release arrives as a handoff bundle (`dist/handoff/`): image tarball, `compose.yml`, `.env.example`, `keycloak/`, `grafana/`, `postgres/`, `caddy/`, `upgrade-live.sh`.

**Upgrading an existing install, including the first release with database roles, the audit key and Mailpit login** (downtime: about a minute for sign-in while Keycloak restarts, a few seconds for the app; Postgres stays up and no volume is touched):

```bash
cd <unpacked bundle>
DEPLOY_DIR=/opt/preflight ./upgrade-live.sh
```

What the script does, in order, and stops at the first failure (a re-run is safe):

1. `pg_dump -Fc` into `/opt/preflight/backups/pre-upgrade-<date>.dump`, verified with `pg_restore -l`.
2. Copies `compose.yml`, `keycloak/`, `grafana/`, `postgres/`, `caddy/`; loads the image; saves the old `.env` as `.env.pre-upgrade`.
3. Adds the new `.env` values if missing (`APP_DB_PASSWORD`, `KEYCLOAK_DB_PASSWORD`, `AUDIT_HMAC_KEY`, `MAILPIT_BASIC_AUTH`), records the audit cutover `AUDIT_KEYED_FROM_SEQ` (first keyed row, once) and sets `PREFLIGHT_TAG`. Keep `AUDIT_HMAC_KEY` somewhere outside the database; it cannot be rotated.
4. Runs `postgres/10-roles.sh` inside the running Postgres (creates `preflight_app` and `keycloak`, hands the `keycloak` schema to its own role).
5. Recreates only Keycloak, now logging in as `keycloak`, and waits until it is healthy.
6. Switches off Direct access grants on `preflight-web` and `preflight-mcp` and turns brute-force protection on in the live realm (the realm file is only imported into an empty Keycloak database).
7. Recreates only the app (migrations run as the owner, the app runs as `preflight_app`), Mailpit, Grafana, LGTM and NATS where their definition changed, and waits for `/readyz`.
8. Checks `/version`, that the audit chain verifies (`preflight audit-verify`) and that `preflight_app` is refused `UPDATE audit_log`.

Postgres itself is not recreated, so its container keeps the old definition until its next restart; the data and roles are already in place. After the script: apply the Caddy snippet (`caddy/Caddyfile.snippet`, the `auth` host now returns 404 for `/admin` and `/realms/master`), sign in, open Audit and press Verify, then run the smoke e2e `BASE_URL=https://preflight.atrix.dev make e2e`.

The promo video routes (`/video`, `/video.mp4`) serve `video.html` and `video.mp4` from `/data/preflight-static/` in the server's Caddy data volume; those files are not in the bundle.

Later releases (no new variables): back up (above), `gunzip -c preflight-app-<tag>.tar.gz | docker load`, set `PREFLIGHT_TAG=<tag>` in `.env`, `$COMPOSE up -d --no-deps app`. Migrations run at start and are forward-only; each is one transaction and the app exits if one fails, leaving the previous schema intact.

Roll back the app by setting the previous `PREFLIGHT_TAG` and `$COMPOSE up -d --no-deps app`. If a migration ran, restore the backup instead (Restore, above).

Grafana and Keycloak configuration files are mounted read-only; changing them needs `$COMPOSE up -d grafana` (provisioning reloads dashboards every 30 s) or `restart keycloak` for the login theme.

**Upgrading to version 2.** The same script. On first start the app applies the new rules once and writes each change to the audit chain; the log says `upgrade` only if it fails, and the app then does not start. What changes, and what happens to requests in flight, is in [the changelog](changelog.md). Afterwards Finance checks last month's exchange rates on the Finance page.

## Alerts

Defined in `deploy/grafana/provisioning/alerting/alerts.yml`; visible at Grafana, Alerting.

| Alert | First check |
|---|---|
| Approve p95 above 300 ms | Postgres CPU and slow queries (Tempo trace of a slow approve), app memory near 256m |
| 5xx rate above 2 percent | `docker logs preflight-app`, `/readyz`, disk space |
| Notification failures | Mailpit reachable, `TEAMS_WEBHOOK_URL`, then replay dead letters |
| Outbox lag above 2 minutes | NATS container, app logs for the relay, restart app |
| Overdue approvals piling up | Business signal, not a fault: reminders and escalation are firing; tell the COO |

## Capacity

Memory limits (compose): app 256m, postgres 512m, nats 128m, keycloak 768m (heap 256 to 512m), mailpit 64m, lgtm 1536m, grafana 256m. If the host is tight, stop `preflight-lgtm` and `preflight-grafana` first: the product works without observability, the app logs a warning and drops telemetry.

## Restore drill log

| Date | Dump | Chain verified | By |
|---|---|---|---|
| (not yet run) | | | |
