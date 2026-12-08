# System

```mermaid
flowchart LR
  subgraph Browser
    web[React app<br/>PWA, TanStack, XState]
  end
  subgraph Host[Single host, Docker compose]
    caddy[Caddy<br/>TLS]
    app[preflight<br/>Go + Fiber v3<br/>API, SCIM, MCP, SPA]
    pg[(Postgres 16<br/>data, outbox, audit)]
    nats[[NATS JetStream]]
    kc[Keycloak<br/>demo OIDC]
    mail[Mailpit<br/>demo inbox]
    lgtm[Grafana LGTM<br/>logs, traces, metrics]
  end
  entra[Microsoft Entra<br/>production OIDC and SCIM]
  teams[Teams webhook]
  claude[Claude API<br/>optional]
  assistant[AI assistant<br/>MCP client]
  web --> caddy --> app
  assistant -->|MCP, bearer token| caddy
  app --> pg
  app <--> nats
  app -->|OIDC| kc
  app -.->|production| entra
  app -->|SMTP| mail
  app -->|adaptive card| teams
  app -->|extract, match| claude
  app -->|OTLP| lgtm
```

## Components

| Component | Role |
|---|---|
| `preflight` (Go, Fiber v3) | One binary. Serves `/api/v1`, `/scim/v2`, `/mcp`, the health endpoints and the built React app from `go:embed`. Same origin, so no CORS. Runs the background workers (River jobs, outbox relay, consumers). |
| Postgres 16 | System of record. Also holds the outbox, idempotency keys, audit chain and River jobs. |
| NATS JetStream | Event bus. Optional: with `NATS_URL` empty the relay runs in Postgres-only mode. |
| Keycloak | Demo identity provider with seeded people. Microsoft Entra replaces it in production by changing the issuer. |
| Mailpit | Catches every email so reviewers can read it. Nothing leaves the host. |
| Grafana LGTM | Loki, Tempo and Prometheus in one container, with provisioned dashboards. |
| Caddy | TLS termination and routing in front of the host services. |

## Request path

1. The browser calls `/api/v1/...` with the `pf_session` cookie. MCP clients send a bearer access token.
2. Middleware sets the request id, parses the trace context, authenticates, and resolves the user and effective roles, including active delegations.
3. The handler calls the domain command. The command runs in one transaction.
4. The response goes back. The outbox relay publishes the events after commit.

## Why a single binary

Fewer moving parts to deploy, version and secure. The web build is embedded, so API and UI always match. The cost is that the web app cannot be scaled apart from the API. For about 120 users that is the right trade. See the ADR on the single binary.
