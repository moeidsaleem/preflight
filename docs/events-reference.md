# Events reference

Domain events are described by `packages/contract/asyncapi.yaml` (AsyncAPI 3). The file is also served at [/docs/api/asyncapi.yaml](/docs/api/asyncapi.yaml). The tables below are generated from it.

How events flow is described in [Event flow](architecture/events.md).

<!-- events-table:start -->
AsyncAPI 3.0.0, version 1.0.0. Content type `application/cloudevents+json`.

### Channels

| Channel | Subject | Messages |
|---|---|---|
| `requestEvents` | `preflight.request.>` | `request.submitted.v1`, `request.step_activated.v1`, `request.step_approved.v1`, `request.step_rejected.v1`, `request.changes_requested.v1`, `request.amount_revised.v1`, `request.approved.v1`, `request.invoice_attached.v1`, `request.invoice_matched.v1`, `request.payment_recorded.v1`, `request.approval_overdue.v1`, `request.withdrawn.v1`, `request.cancelled.v1`, `request.closed.v1`, `request.renewal_created.v1` |
| `directoryEvents` | `preflight.directory.>` | `directory.delegation_started.v1`, `directory.delegation_ended.v1`, `directory.user_provisioned.v1`, `directory.user_deprovisioned.v1` |

### Consumers and publishers

| Operation | Action | Channel | What it does |
|---|---|---|---|
| `publishRequestEvents` | send | `requestEvents` |  |
| `publishDirectoryEvents` | send | `directoryEvents` |  |
| `notifier` | receive | `requestEvents` | durable consumer "notifier" (email |
| `projector` | receive | `requestEvents` | durable consumer "projector" (spend_facts) |
| `escalator` | receive | `requestEvents` | durable consumer "escalator" (River delayed jobs) |
| `matcher` | receive | `requestEvents` | durable consumer "matcher" (AI invoice matching) |
| `sse` | receive | `requestEvents` | durable consumer "sse" (fan-out to browsers and MCP) |

### Messages

#### RequestSubmitted

Type `com.orvane.preflight.request.submitted.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`

#### StepActivated

Type `com.orvane.preflight.request.step_activated.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `step_id: string`, `kind: string`, `approver_id: string`, `due_at?: string`

#### StepApproved

Type `com.orvane.preflight.request.step_approved.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `step_id: string`, `kind: string`, `covered_step_ids?: array`

#### StepRejected

Type `com.orvane.preflight.request.step_rejected.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `step_id: string`, `reason: string`

#### ChangesRequested

Type `com.orvane.preflight.request.changes_requested.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `reason: string`

#### AmountRevised

Type `com.orvane.preflight.request.amount_revised.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `from_rev: integer`, `to_rev: integer`, `classification: string`, `delta_pct: number`

#### RequestApproved

Type `com.orvane.preflight.request.approved.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`

#### InvoiceAttached

Type `com.orvane.preflight.request.invoice_attached.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `attachment_id?: string`

#### InvoiceMatched

Type `com.orvane.preflight.request.invoice_matched.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `attachment_id?: string`, `score?: number`

#### PaymentRecorded

Type `com.orvane.preflight.request.payment_recorded.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `invoice_ref?: string`, `paid_usd_minor?: integer`

#### ApprovalOverdue

Type `com.orvane.preflight.request.approval_overdue.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`, `step_id?: string`, `stage?: string`

#### DelegationStarted

Type `com.orvane.preflight.directory.delegation_started.v1`.

Data fields: `delegation_id?: string`, `delegator_id?: string`, `delegate_id?: string`, `starts_at?: string`, `ends_at?: string`

#### UserProvisioned

Type `com.orvane.preflight.directory.user_provisioned.v1`.

Data fields: `user_id?: string`, `external_id?: string`

#### UserDeprovisioned

Type `com.orvane.preflight.directory.user_deprovisioned.v1`.

Data fields: `user_id?: string`, `handed_over_steps?: integer`, `handed_over_requests?: integer`, `new_owner_id?: string`

#### RequestWithdrawn

Type `com.orvane.preflight.request.withdrawn.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`

#### RequestCancelled

Type `com.orvane.preflight.request.cancelled.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`

#### RequestClosed

Type `com.orvane.preflight.request.closed.v1`.

Data fields: `request_id: string`, `number: string`, `revision_id: string`, `revision_hash: string`, `actor_id: string`, `on_behalf_of?: string`, `total_usd_minor?: integer`, `policy_version?: integer`

#### RenewalCreated

Type `com.orvane.preflight.request.renewal_created.v1`.

Data fields: `request_id?: string`, `revision_id?: string`, `renews_request_id?: string`, `renewal_date?: string`, `total_usd_minor?: integer`

#### DelegationEnded

Type `com.orvane.preflight.directory.delegation_ended.v1`.

Data fields: `delegation_id?: string`, `delegator_id?: string`, `delegate_id?: string`, `starts_at?: string`, `ends_at?: string`

### Envelope

Every event is a CloudEvents 1.0 structured JSON object with these attributes: `specversion`, `id`, `type`, `source`, `subject`, `time`, `datacontenttype`, `traceparent`, `data`.
<!-- events-table:end -->
