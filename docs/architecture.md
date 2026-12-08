# Architecture

Preflight is one Go binary, one Postgres database and one message bus. The design goal is a system a small IT team can run and rely on, with an audit trail that holds up in January.

| Page | What it covers |
|---|---|
| [System](architecture/system.md) | Components, ports, request path, deployment. |
| [State machine](architecture/state-machine.md) | Request lifecycle, generated from the transition table. |
| [Approval engine](architecture/approval-engine.md) | Routing rules, thresholds, skipped steps, revisions, delegation. |
| [Events](architecture/events.md) | Outbox, NATS JetStream, consumers, dead letters. |
| [Data model](architecture/data-model.md) | ERD generated from the migrations. |
| [Security](architecture/security.md) | OIDC, roles, visibility, sensitive requests, audit chain, SCIM. |
| [Idempotency](architecture/idempotency.md) | Keys, versions, single-use links, consumers. |
| [Observability](architecture/observability.md) | Logs, traces, metrics, health, alerts. |

## Principles

1. **Explicit state.** The request lifecycle is a table of transitions in code. An illegal move cannot be written.
2. **One transaction per command.** A command changes the rows, appends the audit record and writes the outbox event in one database transaction.
3. **Money is integers.** Minor units plus an ISO 4217 code. No floats anywhere.
4. **Events are a backbone, not a religion.** The outbox feeds notifications, projections and escalations. The audit chain is written in the command transaction, never by a consumer.
5. **Email never acts.** A link in an email opens a screen behind sign-in. Mail scanners that pre-open links cannot approve anything.
6. **Contract first.** `packages/contract/openapi.yaml` and `asyncapi.yaml` are the source for the web types and these docs, and every API response is validated against them in tests.

## Decisions

Each major choice has an [ADR](adr/README.md): why Go and Fiber, why contract-first, why the outbox and NATS rather than Kafka, why Keycloak and Entra, why a single binary, and the rules for revisions, recurring spend and delegation.
