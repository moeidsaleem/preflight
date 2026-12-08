# ADR: Transactional outbox into NATS JetStream, not Kafka

Status: accepted, 8 Dec 2026. Scope: `apps/api/internal/platform`, `deploy/compose.yml`.

## Context

Approvals trigger email, Teams messages, dashboard projections, escalation timers and SSE updates. These must never be lost when a request commits, and never be sent twice to a person. The system is small: about 120 people, a few thousand events a day.

## Decision

- Every command writes its state change and its domain events (CloudEvents envelope with `traceparent`) in one Postgres transaction. The events table is the outbox and the audit source.
- A relay publishes outbox rows to NATS JetStream, keyed by request id for per-request ordering. Consumers (notifier, projector, escalation scheduler, invoice matcher, SSE fan-out) are durable, at-least-once and idempotent through `processed_events(consumer, event_id)`. Failed deliveries retry with backoff and then land in a dead-letter stream that Admin can inspect and replay.
- A `Publisher` interface keeps a Postgres-only mode (no NATS: the relay delivers in process) and a path to Kafka if volume ever demands it.
- NATS runs as one 128 MB container with JetStream on a named volume.

## Why not Kafka or RabbitMQ

- Kafka needs a JVM broker (or KRaft), more memory than the whole rest of the stack, and operations we do not need at this volume. Its strengths (partitioned throughput, long replay) are not our problem; we replay from Postgres.
- RabbitMQ adds a second broker model (exchanges, queues) and no better delivery guarantee than JetStream for this use.
- Direct publish after commit loses events on a crash between the two; the outbox closes that gap.
- Postgres LISTEN/NOTIFY alone has no durable consumers or replay.

## Consequences

- Delivery is at-least-once, so consumers must be idempotent. This is tested.
- The outbox table grows; a retention job prunes published rows after the audit hash chain has captured them.
- Moving to Kafka later means writing one new `Publisher`; nothing else changes.
