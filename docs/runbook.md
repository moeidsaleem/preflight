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

Application logs are also in Grafana (Explore, Loki, `{service_name="preflight-app"}`). A log line carries `trace_id`; the derived field opens the trace in Tempo. Logs are operational only. The audit trail is the `audit_log` table (hash-chained) and is verified from the Audit screen or `POST /api/v1/audit/verify`.

## Backups

A nightly `pg_dump` runs inside the Postgres container and writes into `/opt/preflight/backups`. The cron entry (root) is:

```cron
15 2 * * * mkdir -p /opt/preflight/backups && docker exec preflight-postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > /opt/preflight/backups/preflight-$(date +\%F).dump && docker exec preflight-postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d keycloak -Fc' > /opt/preflight/backups/keycloak-$(date +\%F).dump && find /opt/preflight/backups -name '*.dump' -mtime +14 -delete
```

It reads `POSTGRES_USER` and `POSTGRES_DB` from the container environment, which is why both are set on the service. Uploaded quotes and invoices live in the `preflight_storage` volume; copy it with the dump:

```bash
docker run --rm -v preflight_storage:/data -v /opt/preflight/backups:/out alpine tar czf /out/storage-$(date +%F).tgz -C /data .
```

## Restore

1. Stop writers: `$COMPOSE stop app`.
2. Restore into a fresh database (keeps the old one for comparison):

   ```bash
   docker exec preflight-postgres psql -U preflight -d postgres -c 'CREATE DATABASE preflight_restore'
   docker exec -i preflight-postgres pg_restore -U preflight -d preflight_restore --no-owner < /opt/preflight/backups/preflight-YYYY-MM-DD.dump
   ```

3. Swap: rename `preflight` to `preflight_old`, `preflight_restore` to `preflight` (`ALTER DATABASE ... RENAME TO ...`, connect to `postgres` first, no active sessions).
4. Start the app, sign in as `elena.petrova`, open Audit, press Verify. The chain must verify. Then drop `preflight_old` once everyone agrees.
5. Restore storage if needed: `docker run --rm -v preflight_storage:/data -v /opt/preflight/backups:/in alpine tar xzf /in/storage-YYYY-MM-DD.tgz -C /data`.

Run the drill once before go-live and note the date at the bottom of this file.

## Keycloak database

The init script creates the `keycloak` role and database on the first start of an empty Postgres volume. On an existing volume create them by hand:

```bash
docker exec preflight-postgres psql -U preflight -d preflight -c "CREATE ROLE keycloak LOGIN PASSWORD '<KEYCLOAK_DB_PASSWORD>'" -c "CREATE DATABASE keycloak OWNER keycloak"
```

## Rotating secrets

Edit `/opt/preflight/.env`, then recreate only the affected containers (`$COMPOSE up -d <service>`).

| Secret | Effect and steps |
|---|---|
| `SESSION_SECRET` | Signs the session cookie and email tokens. Rotating signs everyone out and invalidates unread email links. `openssl rand -hex 32`, `$COMPOSE up -d app`. |
| `SCIM_TOKEN` | Update the bearer in the identity provider at the same time. `openssl rand -hex 24`. |
| `POSTGRES_PASSWORD` | `ALTER ROLE preflight PASSWORD '...'` inside Postgres first, then change `.env`, then `up -d app`. |
| `KEYCLOAK_DB_PASSWORD` | Same pattern for the `keycloak` role, then `up -d keycloak`. |
| `KEYCLOAK_ADMIN_PASSWORD` | Used only for the first bootstrap; change it in the admin console, then update `.env`. |
| `GRAFANA_ADMIN_PASSWORD` | `up -d grafana`. The login form is disabled; the password is only for provisioning. |
| `ANTHROPIC_API_KEY` | Empty value switches AI prefill and invoice matching off cleanly. `up -d app`. |

Demo user passwords (`preflight`) live in the realm import. To change them, edit `docs/demo-users.csv` or `DEMO_PASSWORD`, run `make realm`, and re-import (new realm file is only read on an empty Keycloak database; otherwise change them in the admin console).

## Dead letters

Events that fail after their retries land in the dead-letter stream and are listed in Admin, Dead letters (`GET /api/v1/admin/dead-letters`). To replay:

1. Fix the cause first (Mailpit down, a bad webhook URL). Watch `preflight_notifications_failed_total` and `preflight_dead_letters` on the business dashboard.
2. Admin screen: select the entry, Replay (`POST /api/v1/admin/dead-letters/{id}/replay`). Consumers are idempotent (`processed_events`), so replaying twice sends one notification.
3. If the outbox itself is stuck (alert "Outbox lag above 2 minutes"): `curl https://preflight.atrix.dev/readyz`, check NATS (`docker logs preflight-nats`), restart the app. The relay resumes from the oldest unpublished outbox row.

To rebuild dashboards from the event log: Admin, Projections, Rebuild (`POST /api/v1/admin/projections/rebuild`).

## Upgrading

1. Receive the handoff bundle (`dist/handoff/`): image tarball, `compose.yml`, `.env.example`, `keycloak/`, `grafana/`, `postgres/`.
2. Take a backup (above).
3. `gunzip -c preflight-app-<tag>.tar.gz | docker load`, set `PREFLIGHT_TAG=<tag>` in `.env`.
4. `$COMPOSE up -d app`. Migrations run at start and are forward-only; the app exits if one fails, leaving the previous schema intact because each migration is one transaction.
5. Check `/readyz` and `/version` (commit matches), sign in, run the smoke e2e: `BASE_URL=https://preflight.atrix.dev make e2e`.
6. Roll back by setting the previous `PREFLIGHT_TAG`, `up -d app`. If a migration ran, restore the backup taken in step 2 instead.

Grafana and Keycloak configuration files are mounted read-only; changing them needs `$COMPOSE up -d grafana` (provisioning reloads dashboards every 30 s) or `restart keycloak` for the login theme.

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
