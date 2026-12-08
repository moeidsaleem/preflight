# Observability

## Logs

`log/slog` writes JSON, one line per event, with `trace_id`, `span_id`, `request_id`, `actor_id`, route, status and latency. The logger redacts quote contents, tokens and personal data. Application logs are operational and short-lived. They are not the audit trail. The audit trail is a table in Postgres.

## Traces

OpenTelemetry covers the Fiber handlers, pgx queries and River jobs. The `traceparent` of a command is stored on its outbox event, so the email, the Teams message and the projection that follow a click appear in the same trace in Tempo.

```mermaid
flowchart LR
  click[Click in the browser] --> api[API command<br/>trace_id T]
  api --> db[(Postgres<br/>outbox row carries traceparent T)]
  db --> relay[Outbox relay]
  relay --> nats[[NATS]]
  nats --> notifier[Notifier<br/>span joins T]
  notifier --> mail[Email in Mailpit]
  api -- OTLP --> lgtm[Tempo, Loki, Prometheus]
  notifier -- OTLP --> lgtm
  lgtm --> grafana[Grafana dashboards and alerts]
```

## Metrics

| Group | Metrics |
|---|---|
| RED per endpoint | Rate, errors, duration. |
| Business | Requests submitted, time to approve per step (p50, p95), pending per approver, overdue approvals, notification failures, queue depth and lag, AI extraction confidence. |

## Grafana

The `grafana/otel-lgtm` container runs Loki, Tempo and Prometheus with provisioned dashboards and alert rules from files in `deploy/grafana`. Reviewers get a read-only Grafana at https://grafana.preflight.atrix.dev with anonymous viewer access.

## Health

| Endpoint | Meaning |
|---|---|
| `/livez` | The process is up. |
| `/readyz` | Database and bus are reachable. |
| `/version` | Build information, AI mode and bus mode. |

Each is served at the root and under `/api/v1`.

## Service levels

- Approve p95 under 300 ms.
- 99 percent of notifications sent within 2 minutes.

Alerts and what to do about each are in [Operations](../operations.md).
