# Preflight

Spend approvals for Orvane Group: request before you spend, approve on your phone, audit in January.
Go (Fiber v3) API + React web in one binary, Postgres, NATS JetStream outbox, OIDC (Keycloak demo, Entra in production), SCIM, MCP server, AI quote and invoice reading.

Status: under construction. See `docs/BUILD.md`, `docs/inputs/`, `packages/contract/`.

## Run it

One command on a laptop (Docker with compose v2, Node 22 with pnpm, Go for `make seed`):

```bash
make dev        # builds the image, starts app, Postgres, NATS, Keycloak, Mailpit, Grafana (OTLP into LGTM)
make seed       # loads the Orvane demo organisation (idempotent)
```

| What | Local URL | Public (Maximus) |
|---|---|---|
| App | http://localhost:8088 | https://preflight.atrix.dev |
| Docs | http://localhost:8088/docs | https://preflight.atrix.dev/docs |
| Keycloak (sign-in) | http://localhost:8180 | https://auth.preflight.atrix.dev |
| Mailpit (all demo email) | http://localhost:8125 | https://mail.preflight.atrix.dev |
| Grafana (read-only) | http://localhost:3010 | https://grafana.preflight.atrix.dev |

Sign in as any demo person; the password is `preflight` (`nadia.frost` COO, `tom.becker` Finance, `daniel.reyes` IT approver, `karim.saleh` admin, `elena.petrova` auditor, `leila.haddad` requester). The full list is in `docs/demo-users.csv` and the app's Demo page.

| Target | Does |
|---|---|
| `make infra` | everything except the app (run API and web natively) |
| `make test` / `make lint` / `make vuln` | Go and web tests, golangci-lint and eslint, govulncheck |
| `make e2e` | Playwright against `BASE_URL` (desktop 1440 and phone 390, real Keycloak login); `BASE_URL=https://preflight.atrix.dev make e2e` for the live site |
| `make build` / `make image` / `make sbom` | docs, web and Go build, OCI image, SPDX SBOM into `dist/sbom/` |
| `make lighthouse` | mobile Lighthouse reports into `docs/lighthouse/` |
| `make realm` / `make dashboards` | regenerate the Keycloak realm users and the Grafana dashboards |
| `make reset` | local only: wipe the local volumes and start over |
| `make handoff` | image tarball and deploy bundle in `dist/handoff/` for the server owner |

Operations (backup, restore, rotating secrets, replaying dead letters, upgrading) are in `docs/runbook.md`. The same checks run in GitHub Actions (`.github/workflows/ci.yml`); they all run locally too.
