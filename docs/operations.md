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

To deploy: pull the new image, run `docker compose up -d`, wait for `/api/v1/readyz`, and check `/api/v1/version`. Migrations run at start and are forward-only.

## Configuration

Everything is an environment variable. The table is generated from the example file.

<!-- env-table:start -->
From `deploy/.env.example`.

| Variable | Example or default | Notes |
|---|---|---|
| `POSTGRES_USER` | `preflight` | --- Postgres --- |
| `POSTGRES_DB` | `preflight` |  |
| `POSTGRES_PASSWORD` |  |  |
| `KEYCLOAK_DB_PASSWORD` |  |  |
| `PUBLIC_URL` | `https://preflight.atrix.dev` | --- Public URLs --- |
| `KC_HOSTNAME` | `https://auth.preflight.atrix.dev` |  |
| `GRAFANA_ROOT_URL` | `https://grafana.preflight.atrix.dev` |  |
| `KEYCLOAK_ADMIN` | `admin` | --- Keycloak / Grafana admin --- |
| `KEYCLOAK_ADMIN_PASSWORD` |  |  |
| `GRAFANA_ADMIN_PASSWORD` |  |  |
| `DEMO_MODE` | `true` | --- App --- |
| `LOG_LEVEL` | `info` |  |
| `SESSION_SECRET` |  | Signs the pf_session cookie and single-use email tokens (openssl rand -hex 32) |
| `SCIM_TOKEN` |  | SCIM 2.0 bearer token (openssl rand -hex 24) |
| `TEAMS_WEBHOOK_URL` |  | Teams incoming-webhook URL; empty = payload is only shown in the demo UI |
| `ANTHROPIC_API_KEY` |  | AI quote/invoice reading; empty = feature switches off cleanly |
| `AI_MODEL` | `claude-sonnet-5-5` |  |
| `PREFLIGHT_IMAGE` | `preflight-app` | --- Image selection (scripts/deploy.sh sets these) --- |
| `PREFLIGHT_TAG` | `latest` |  |
| `LGTM_TAG` | `0.8.1` |  |
<!-- env-table:end -->

## Backups and restore drill

- A nightly `pg_dump` runs inside the Postgres container and is kept on the host.
- Uploaded quotes and invoices live in `STORAGE_DIR`. Back it up with the dump.
- **Restore drill** (run it once before go-live and after major changes): start a scratch Postgres, restore the latest dump with `pg_restore`, start the app against it with a fresh `STORAGE_DIR` copy, then sign in and call `GET /audit/verify`. The chain must verify. Record the date and result in the runbook.
- RPO is 24 hours with nightly dumps. Shorten it with WAL archiving if Orvane needs less.

## Microsoft Entra for production

1. Register an application in Entra for the web app. Redirect URI: `https://<host>/auth/callback`. Enable the authorization code flow with PKCE.
2. Set `OIDC_ISSUER` to `https://login.microsoftonline.com/<tenant-id>/v2.0` and `OIDC_CLIENT_ID` to the application id.
3. Add the optional claims `email` and `preferred_username` to the ID token.
4. Remove `DEMO_MODE`. Remove the Keycloak container.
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

| Alert | What it means | What to do |
|---|---|---|
| App down | `/readyz` failing | Check container logs. Check Postgres and NATS. Roll back the image if the last deploy caused it. |
| Outbox lag high | Events are not being published | Check NATS. Check the relay log. Events are safe in Postgres. |
| Dead letters present | A consumer failed past its retries | Open Admin, Dead letters. Fix the cause, then replay. |
| Notification failures | Email or Teams send errors | Check SMTP and the webhook URL. Failed sends are retried. |
| Approvals overdue | Reminders and escalations are firing | No action. Tell the approver. |
| Error rate high | 5xx above the threshold | Open the trace in Grafana. Check the last deploy. |
| Audit verify failed | A hash in the chain does not match | Treat as an incident. Restore from backup into a scratch database and compare. |
