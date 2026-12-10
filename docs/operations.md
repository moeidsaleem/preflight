# Operations

How to run Preflight: deploy, configure, back up, connect production identity, receive Teams messages, scale and respond to alerts. The step-by-step procedures for the live host are in the [runbook](runbook.md).

## Deploy

The stack is a Docker compose project named `preflight` in `/opt/preflight` on the host.

| Container | Port | Public URL |
|---|---|---|
| `preflight-app` | 8080 | https://preflight.atrix.dev |
| `preflight-keycloak` | 8080 | https://auth.preflight.atrix.dev |
| `preflight-mailpit` | 8025 UI | https://mail.preflight.atrix.dev |
| `preflight-grafana` | 3000 | https://grafana.preflight.atrix.dev |
| `preflight-postgres`, `preflight-nats`, `preflight-lgtm` | internal only | none |

Rules for the host:

- Secrets live in `/opt/preflight/.env` on the server. Never in git.
- Never run `docker compose down -v`. It deletes the database volume.
- Postgres, NATS and the LGTM container publish no ports to the host.
- The app serves this documentation at `/docs` from `apps/docs/dist`. The docs are built with `pnpm --dir apps/docs build` and copied into the image.

To deploy a new version, follow **Upgrading** in the [runbook](runbook.md): take a backup, load the image from the handoff bundle, set `PREFLIGHT_TAG`, run `docker compose up -d app`, then check `/readyz` and `/version`. Migrations run at start and are forward-only. To roll back, set the previous tag. If a migration ran, restore the backup.

## Configuration

Everything is an environment variable. The table is generated from the example file.

<!-- env-table:start -->
From `deploy/.env.example`.

| Variable | Example or default | Notes |
|---|---|---|
| `POSTGRES_USER` | `preflight` | --- Postgres --- |
| `POSTGRES_DB` | `preflight` |  |
| `POSTGRES_PASSWORD` |  |  |
| `APP_DB_PASSWORD` |  | The app connects as preflight_app and Keycloak as keycloak: separate passwords (openssl rand -hex 24) |
| `KEYCLOAK_DB_PASSWORD` |  |  |
| `PUBLIC_URL` | `https://preflight.atrix.dev` | --- Public URLs --- |
| `KC_HOSTNAME` | `https://auth.preflight.atrix.dev` |  |
| `GRAFANA_ROOT_URL` | `https://grafana.preflight.atrix.dev` |  |
| `KEYCLOAK_ADMIN` | `admin` | --- Keycloak / Grafana admin --- |
| `KEYCLOAK_ADMIN_PASSWORD` |  |  |
| `GRAFANA_ADMIN_PASSWORD` |  |  |
| `MAILPIT_BASIC_AUTH` | `reviewer:preflight-inbox` | Mailpit inbox login, user:password. Demo-only value, also printed in docs/demo.md for reviewers. |
| `DEMO_MODE` | `true` | --- App --- |
| `SEED_ON_START` | `true` | Seeds the Orvane demo organisation (120 people, 58 requests) once, when the users table is empty |
| `LOG_LEVEL` | `info` |  |
| `SESSION_SECRET` |  | Signs the pf_session cookie and single-use email tokens (openssl rand -hex 32) |
| `AUDIT_HMAC_KEY` |  | Losing it means the keyed part of the chain can no longer be verified; changing it breaks verification from the first keyed row. |
| `AUDIT_KEYED_FROM_SEQ` | `1` | the sequence of the first keyed row (scripts/upgrade-live.sh sets it); it is what stops the log being rewritten as unkeyed. |
| `SCIM_TOKEN` |  | SCIM 2.0 bearer token (openssl rand -hex 24) |
| `TEAMS_WEBHOOK_URL` |  | Teams incoming-webhook URL; empty = payload is only shown in the demo UI |
| `ANTHROPIC_API_KEY` |  | AI quote/invoice reading; empty = feature switches off cleanly |
| `AI_MODEL` | `claude-haiku-5-5` |  |
| `AI_READS_PER_USER_PER_DAY` | `20` | Daily caps on AI reads (UTC day). Per person and for everyone together. Unset or 0 = the defaults shown. |
| `AI_READS_GLOBAL_PER_DAY` | `200` |  |
| `PREFLIGHT_IMAGE` | `preflight-app` | --- Image selection --- |
| `PREFLIGHT_TAG` |  | REQUIRED, no default: the commit SHA printed by scripts/deploy.sh (images are never tagged latest) |
| `LGTM_TAG` | `0.8.1` |  |
<!-- env-table:end -->

## Backups and restore drill

- A nightly `pg_dump` runs inside the Postgres container at 02:15 and is kept on the host for 14 days. Keycloak's database is dumped with it.
- Uploaded quotes and invoices live in `STORAGE_DIR`. Back it up with the dump.
- **Restore drill** (run it once before go-live and after major changes): start a scratch Postgres, restore the latest dump with `pg_restore`, start the app against it with a fresh `STORAGE_DIR` copy, then sign in as the auditor and run Verify on the Audit screen (`GET /audit/verify`). The chain must verify. Record the date and result in the runbook.
- RPO is 24 hours with nightly dumps. Shorten it with WAL archiving if Orvane needs less.

## Microsoft Entra for production

1. Register an application in Entra for the web app. Redirect URI: `https://<host>/auth/callback`. Enable the authorization code flow with PKCE.
2. Set `OIDC_ISSUER` to `https://login.microsoftonline.com/<tenant-id>/v2.0` and `OIDC_CLIENT_ID` to the application id.
3. Add the optional claims `email` and `email_verified` to the ID token and the access token. Preflight matches people on a verified email only: a token without `email_verified: true` is refused (the demo Keycloak is the one exception, because its realm sets the flag for every user). Tokens are also checked for audience: the ID token must be issued to `OIDC_CLIENT_ID`, and bearer tokens for MCP and API clients to `OIDC_CLIENT_ID`, `OIDC_MCP_CLIENT_ID` (default `preflight-mcp`) or the MCP resource URL. A token issued to any other application of the tenant is rejected.
4. Remove `DEMO_MODE`. Remove the Keycloak container. Outside demo mode the app refuses to start on the default `SESSION_SECRET`, on a `SESSION_SECRET` shorter than 32 characters, and without `AUDIT_HMAC_KEY`.
5. Users must exist in Preflight before they sign in. Create them with SCIM.

## SCIM provisioning from Entra

1. In Entra, add an enterprise application with provisioning mode Automatic.
2. Tenant URL: `https://<host>/scim/v2`. Secret token: the value of `SCIM_TOKEN`.
3. Map `userName` to email, `externalId` to the object id, `displayName`, `manager`, and `active`.
4. Assign users and groups. The monthly joiners and leavers then flow in on their own.
5. When a user is deprovisioned, their pending approvals and open requests go to their manager. Admin sees the result under SCIM status.

## Teams webhook

1. In the Teams channel, add a Workflows webhook that accepts an adaptive card.
2. Put the URL in `TEAMS_WEBHOOK_URL` or in Admin, Notification settings.
3. Preflight posts an adaptive card for each approval it assigns. The card has a link that opens the confirm screen. It has no approve button, by design.
4. In demo mode with no URL set, the payload is shown in the notification log instead of being sent.

## Scaling

- The app is stateless apart from `STORAGE_DIR`. Run several replicas behind Caddy if needed, and move uploads to shared storage first.
- Postgres is the first limit. Index and projection tables keep dashboard reads cheap. A read replica is the next step.
- The outbox relay takes a database lock, so only one replica relays at a time.
- NATS JetStream persists on its volume. A three-node cluster is the production shape.

## Alerts and what to do

Alert rules are code, in `deploy/grafana/provisioning/alerting/alerts.yml`, and show under Alerting in Grafana. The runbook has the commands for each response.

| Alert | What it means | What to do |
|---|---|---|
| Approve p95 above 300 ms | Approvals are slow | Open a slow approve trace in Tempo. Check Postgres load and app memory. |
| 5xx rate above 2 percent | The API is failing | Read the app logs and `/readyz`. Check disk space. Roll back if the last deploy caused it. |
| Notification failures | Email or Teams sends are failing | Check Mailpit and `TEAMS_WEBHOOK_URL`, then replay the dead letters. |
| Outbox lag above 2 minutes | Events are not reaching consumers | Check NATS and the relay log. Events are safe in Postgres. Restart the app. |
| Overdue approvals piling up | Reminders and escalations are firing | Not a fault. Tell the approver or the COO. |
| Audit verify failed | A hash in the chain does not match | Treat as an incident. Restore a backup into a scratch database and compare. |

Service levels: approve p95 under 300 ms and 99 percent of notifications sent within 2 minutes. See `docs/slo.md`.
