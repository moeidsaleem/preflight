# Idempotency and concurrency

Approvals are retried by phones with bad signal, by people who tap twice, and by an offline queue. The system makes each of those safe.

## Idempotency keys

Every POST, PUT, PATCH and DELETE requires an `Idempotency-Key` header, a UUID the web app creates for each user action.

| Case | Result |
|---|---|
| New key | The command runs. The response is stored with the key, the actor, the route and a hash of the body, in the same transaction. |
| Same key, same body | The stored response is replayed. Nothing runs twice. |
| Same key, different body | 422, code `idempotency_conflict`. |
| Same key while the first call is still running | 409. |

Keys expire after 24 hours.

```mermaid
sequenceDiagram
  participant W as Web app
  participant A as API
  participant DB as Postgres
  W->>A: POST approve, Idempotency-Key K, body B
  A->>DB: begin, insert key K with hash(B)
  A->>DB: change state, audit row, outbox row
  A->>DB: store response under K, commit
  A-->>W: 200
  Note over W,A: the phone retries after a bad connection
  W->>A: POST approve, Idempotency-Key K, body B
  A->>DB: find K, same hash(B)
  A-->>W: 200 stored response, nothing runs twice
```

## Version checks

Every request has a `version`. Commands send `If-Match: <version>`. Approve and reject also send the `revision_hash` the approver saw. If the amount changed in the meantime, the call fails with 412 `stale_revision`. An approver always approves exactly what they saw.

## Email links

A link never acts on GET. The token is single-use and bound to the revision. Opening it shows a confirm screen behind sign-in.

## Event consumers

Delivery is at least once. Each consumer records `(consumer, event_id)` in `processed_events` and skips repeats. Notifications are de-duplicated on event, recipient and channel. SCIM upserts use `externalId`.

## Offline

The installed web app queues an approval made offline with its idempotency key. When the network returns, the queue replays. If the same approval was already applied, the server returns the stored response.

## Money

Integers in minor units plus an ISO currency. Conversion uses the rate locked on the revision. The paid amount may differ and is recorded separately.
