# Preflight

Spend approvals for Orvane Group (a fictional commodities company, ~120 people, Dubai HQ and sites across Central and East Africa): request before you spend, approve on your phone, audit in January. Go (Fiber v3) API and React web in one binary, Postgres, NATS JetStream outbox, OIDC single sign-on, SCIM, an MCP server and AI quote and invoice reading.

## Try it

| What | Link |
|---|---|
| App (reviewer demo environment) | https://preflight.atrix.dev |
| Documentation | https://preflight.atrix.dev/docs |
| Reviewer demo guide (a 10-minute tour, people and what to try as each) | [docs/demo.md](docs/demo.md) |
| Demo inbox (every email Preflight sends; credentials in the demo guide) | https://mail.preflight.atrix.dev |
| Grafana (read-only dashboards: RED, approval times, queue lag) | https://grafana.preflight.atrix.dev |
| One-page note: what was built, assumed, left out and why, what next | [docs/note.md](docs/note.md) |
| Requirements traceability | [docs/traceability.md](docs/traceability.md) |

**Signing in.** Preflight has no password of its own. Open the app, pick a person in the switcher and you land on the company sign-in (Keycloak here, standing in for Microsoft Entra). Every demo password is `preflight`.

| Role | Sign in as | Try |
|---|---|---|
| Requester | `leila.haddad` | raise an IT request with a quote; watch the Approval Rail |
| Line manager | `amara.okafor` | approve on a phone-size screen with slide-to-approve |
| Line manager (technology) | `daniel.reyes` | approves the technology team; IT items then go to the COO |
| COO | `nadia.frost` | approves large commitments; delegation to Omar while away |
| Finance | `tom.becker` | approved, invoiced and paid pipeline; mark paid with invoice reference |
| Admin | `karim.saleh` | policy versions and thresholds, categories, users, SCIM, dead letters |
| Auditor | `elena.petrova` | search the audit log, verify the hash chain, export CSV |

The full list of about 120 people is in [docs/demo-users.csv](docs/demo-users.csv). All data is invented.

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

Sign in as any demo person; the password is `preflight` (`nadia.frost` COO, `tom.becker` Finance, `daniel.reyes` technology lead, `karim.saleh` admin, `elena.petrova` auditor, `leila.haddad` requester). The full list is in `docs/demo-users.csv` and the app's Demo page.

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
