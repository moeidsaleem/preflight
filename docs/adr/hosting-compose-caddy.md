# ADR: Docker compose on Maximus behind Caddy

Status: accepted, 8 Dec 2026. Scope: `deploy/`.

## Context

Preflight has to be reachable on a public HTTPS address for a reviewer, run on a shared small server (Maximus) next to other projects, and be reproducible on a laptop with one command. The server is owned by a DevOps engineer who already runs Caddy for TLS.

## Decision

- One compose project named `preflight`, deployed in `/opt/preflight`. Seven containers with fixed names: `preflight-app`, `-keycloak`, `-mailpit`, `-grafana`, `-postgres`, `-nats`, `-lgtm`.
- Two external networks that the server owner created: `atrix-web` (only app, Keycloak, Mailpit and Grafana join it, so Caddy can reach them by name) and `preflight_internal` (10.97.0.0/24, everything). The compose file creates no networks of its own, and Postgres, NATS and the telemetry container publish no host ports.
- Every service has `mem_limit` and `cpus`. The sum is about 3.4 GB; the app itself is 256 MB because it is one Go binary that embeds the web app.
- Secrets only in `/opt/preflight/.env` on the server; the repo ships `.env.example` with names only.
- Named volumes for state. The runbook forbids `down -v`.
- TLS and routing stay in Caddy: four hostnames (`preflight`, `auth.preflight`, `mail.preflight`, `grafana.preflight` under atrix.dev). Keycloak runs with `KC_PROXY_HEADERS=xforwarded` and a fixed public `KC_HOSTNAME`; the app reaches it over the internal network with the public issuer URL for token validation.
- The image is plain OCI and the compose file avoids Docker-only features, so Podman compose can run it. A separate `compose.dev.yml` publishes localhost ports and uses its own network for laptops and CI.

## Why not the alternatives

- Kubernetes: far more machinery than one box and one reviewer need.
- Systemd units and bare binaries: no clean story for Keycloak, Postgres and the telemetry stack, and no reproducible laptop path.
- Platform-as-a-service: the review wants the whole stack, including Keycloak and Grafana, on infrastructure we control.

## Consequences

- One host is a single point of failure. Acceptable for a demo; the runbook has backup, restore and a restore drill.
- The deploy step is a handoff bundle (image tarball, compose file, realm, dashboards) rather than a registry pull, because the server has no registry.
