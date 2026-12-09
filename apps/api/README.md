# Preflight API

Go 1.26, Fiber v3, Postgres 16 (pgx), goose migrations, one binary that also serves the web app and the docs.
HTTP contract: `packages/contract/openapi.yaml` (served under `/api/v1`). Events: `packages/contract/asyncapi.yaml`.

## Layout

| Path | What it is |
|---|---|
| `cmd/api` | The server: migrates, starts the platform lane (outbox relay, bus, notifier, jobs, SCIM, SSE), mounts REST, MCP, docs and the web app |
| `cmd/seed` | Builds Orvane Group: 120 people, sites, categories, projects and trips, FX, policy v1, 58 requests in every state |
| `db/migrations` | goose SQL. `00001` schema, `00002` core additions, `00003` demo tamper, `00200` platform |
| `internal/domain/*` | Pure rules, no database: `money`, `workflow` (the state table), `approval` (route, decide, split), `revision`, `delegation`, `access`, `policy` |
| `internal/app` | Commands and queries. Loads facts, asks the domain, writes state + audit chain + outbox in one transaction |
| `internal/httpapi` | Handlers, auth (OIDC code flow, bearer, session cookie), idempotency, problem+json, MCP backend |
| `internal/seed` | The seed data and the request history |
| `internal/ai`, `internal/mcp` | Quote and invoice reading, MCP server (other lanes) |
| `internal/platform` | Asynchronous half (platform lane) |

## Run it

```sh
# Postgres 16 with user, password and database `preflight`, then:
export DATABASE_URL='postgres://preflight:preflight@localhost:5432/preflight?sslmode=disable'
export DEMO_MODE=true DEV_AUTH=true        # DEV_AUTH trusts X-Dev-User: nadia.frost, local only
go run ./cmd/seed                          # migrates and seeds (skips if people exist)
go run ./cmd/api                           # :8080
curl -H 'X-Dev-User: nadia.frost' localhost:8080/api/v1/dashboard/brief
```

In the image the same code is a subcommand: `preflight seed` (add `--force` to seed a non-empty database), `preflight migrate`,
or set `SEED_ON_START=true` to seed Orvane Group once, when the directory is empty (the live demo does this).

Real sign-in needs `OIDC_ISSUER` (Keycloak realm `preflight`), see `deploy/.env.example` for every variable.
Demo people and their stories: `docs/DEMO-USERS.md` (password `preflight`).

## Test it

```sh
go test -p 1 ./...                         # needs Docker (testcontainers Postgres); one package at a time
PREFLIGHT_REQUIRE_DOCKER=1 go test ./...  # fail instead of skip when Docker is down
UPDATE_DOCS=1 go test ./internal/domain/workflow   # regenerates docs/state-machine.md from the table
```

What the tests cover:

- `domain/*`: table tests named after lines of the call ("Priya: COO not asked twice"), property tests (pgregory.net/rapid) for money and routes, the state table checked for every state and command, the Mermaid diagram checked against `docs/state-machine.md`.
- `app`: the flows on a real database (revisions, delegation, finance, split, policy versions, tampering, SQL visibility against the domain rule for every person and request).
- `httpapi`: idempotency (double tap, same key different body), If-Match, sensitive requests through the API, MCP, and **every response checked against `openapi.yaml`**.
- `seed`: builds the whole organisation and verifies the audit chain.
