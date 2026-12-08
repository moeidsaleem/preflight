# Event flow

Domain events are CloudEvents 1.0 JSON objects. A command writes the state change, the audit record and the event in one transaction. A relay then publishes the event to NATS JetStream. Consumers read from NATS and do the slow or external work.

```mermaid
sequenceDiagram
  participant U as Browser
  participant A as API command
  participant P as Postgres
  participant R as Outbox relay
  participant N as NATS JetStream
  participant C as Consumers
  U->>A: POST approve (Idempotency-Key, If-Match)
  A->>P: one transaction: state, audit row, outbox row
  A-->>U: 200 with the new state
  R->>P: read unpublished outbox rows
  R->>N: publish preflight.request.step_approved
  R->>P: mark published
  N->>C: deliver (at least once)
  C->>P: processed_events insert (consumer, event_id)
  C->>C: act: email, Teams, projection, SSE, matcher
```

## Why an outbox

If the command wrote to Postgres and then published to NATS, a crash between the two would lose the event. With the outbox the event row commits with the state, so it cannot be lost. The relay can be restarted at any time. The traceparent of the click is stored on the event, so async work joins the same trace.

## Consumers

| Consumer | Does | Notes |
|---|---|---|
| notifier | Email, Teams card, in-app notification | De-duplicated by event, recipient and channel. |
| projector | Keeps the `spend_facts` table for dashboards | Can be rebuilt from the event log from Admin. |
| escalator | Reminder and escalation timers | River delayed jobs. |
| matcher | AI invoice matching | Off when no API key is set. |
| sse | Live updates to browsers and MCP clients | Invalidates cached queries in the web app. |

## Delivery rules

- At least once delivery. Every consumer inserts `(consumer, event_id)` into `processed_events` first and skips duplicates, so the effect is once.
- Ordering is kept per request, because the subject key is the request id.
- A failing message is retried with backoff, then moved to the dead-letter table. Admin sees dead letters and can replay one.
- Readers must ignore unknown fields. New fields can be added without a version bump. A breaking change gets a new type version.
- Without NATS (`NATS_URL` empty) the relay hands events to the in-process consumers straight from the outbox table. The behaviour is the same, with less replay power.

## Catalogue

The full list of event types, subjects and payload fields is in the [events reference](../events-reference.md), generated from `packages/contract/asyncapi.yaml`.
