# Data model

The schema is created by goose migrations in `apps/api/db/migrations`. The diagram and tables below are generated from those files, so they match the database.

Notes on the design:

- **Revisions are rows.** A request has many revisions. Each stores the amount, currency, locked FX rate, USD amount, term, total commitment and a content hash. Approvals bind to a revision.
- **Money** is `bigint` minor units with a three-letter currency. The FX rate is `numeric(20,10)`.
- **Audit** (`audit_log`) is append-only. Each row stores `prev_hash` and `hash`. See [Security](security.md).
- **Outbox** (`outbox`) holds events until the relay publishes them. `processed_events` records consumer progress. `dead_letters` holds failures.
- **Idempotency** keys are in `idempotency_keys`. Single-use email links are in `action_tokens`.
- **AI read caps** are counted in `ai_read_usage` (one row per scope and UTC day), `ai_read_events` (retry guard) and `ai_read_cap_hits` (refusals). See [AI](../ai.md).
- **`spend_facts`** is a projection for the dashboard, rebuilt from events.

<!-- erd:start -->
```mermaid
erDiagram
  users |o--o{ users : "manager_id"
  departments |o--o{ users : "department_id"
  sites |o--o{ users : "site_id"
  users ||--o{ delegation_allowed : "delegator_id"
  users ||--o{ delegation_allowed : "delegate_id"
  users ||--o{ delegations : "delegator_id"
  users ||--o{ delegations : "delegate_id"
  users ||--o{ delegations : "created_by"
  users |o--o{ projects : "owner_id"
  departments |o--o{ projects : "department_id"
  sites |o--o{ projects : "site_id"
  users |o--o{ policies : "created_by"
  users ||--o{ requests : "requester_id"
  users ||--o{ requests : "owner_id"
  departments |o--o{ requests : "department_id"
  sites |o--o{ requests : "site_id"
  categories ||--o{ requests : "category_id"
  projects |o--o{ requests : "project_id"
  requests |o--o{ requests : "renews_request_id"
  policies |o--o{ requests : "policy_version"
  requests ||--o{ request_revisions : "request_id"
  users ||--o{ request_revisions : "created_by"
  requests |o--o{ attachments : "request_id"
  users ||--o{ attachments : "uploaded_by"
  requests ||--o{ approval_steps : "request_id"
  request_revisions ||--o{ approval_steps : "revision_id"
  users ||--o{ approval_steps : "approver_id"
  users |o--o{ approval_steps : "decided_by"
  users |o--o{ approval_steps : "on_behalf_of"
  users |o--o{ approval_steps : "escalated_to"
  requests ||--o{ comments : "request_id"
  users ||--o{ comments : "author_id"
  requests ||--o{ payments : "request_id"
  attachments |o--o{ payments : "invoice_attachment_id"
  users |o--o{ payments : "recorded_by"
  attachments ||--o{ invoice_matches : "attachment_id"
  requests ||--o{ invoice_matches : "request_id"
  users |o--o{ invoice_matches : "decided_by"
  users |o--o{ audit_log : "actor_id"
  users |o--o{ audit_log : "on_behalf_of"
  users ||--o{ notifications : "recipient_id"
  requests |o--o{ notifications : "request_id"
  requests ||--o{ action_tokens : "request_id"
  approval_steps ||--o{ action_tokens : "step_id"
  request_revisions ||--o{ action_tokens : "revision_id"
  users ||--o{ action_tokens : "user_id"
  requests |o--o{ spend_facts : "request_id"
  users |o--o{ departments : "head_user_id"
  request_revisions |o--o{ requests : "current_revision_id"
  request_revisions |o--o{ requests : "approved_revision_id"
  requests ||--o{ read_receipts : "request_id"
  users ||--o{ read_receipts : "user_id"
  approval_steps ||--o{ step_escalations : "step_id"
  users |o--o{ step_escalations : "notified_user_id"
  delegations |o--o{ delegation_endings : "delegation_id"
  sites {
    uuid id PK
  }
  departments {
    uuid id PK
    uuid head_user_id FK
  }
  users {
    uuid id PK
    uuid manager_id FK
    uuid department_id FK
    uuid site_id FK
  }
  delegation_allowed {
    uuid delegator_id PK
    uuid delegate_id PK
  }
  delegations {
    uuid id PK
    uuid delegator_id FK
    uuid delegate_id FK
    uuid created_by FK
  }
  categories {
    uuid id PK
  }
  projects {
    uuid id PK
    uuid owner_id FK
    uuid department_id FK
    uuid site_id FK
  }
  policies {
    int version PK
    uuid created_by FK
  }
  fx_rates {
    uuid id PK
  }
  requests {
    uuid id PK
    uuid requester_id FK
    uuid owner_id FK
    uuid department_id FK
    uuid site_id FK
    uuid category_id FK
    uuid project_id FK
    uuid current_revision_id FK
    uuid approved_revision_id FK
    uuid renews_request_id FK
    int policy_version FK
  }
  request_revisions {
    uuid id PK
    uuid request_id FK
    uuid created_by FK
  }
  attachments {
    uuid id PK
    uuid request_id FK
    uuid uploaded_by FK
  }
  approval_steps {
    uuid id PK
    uuid request_id FK
    uuid revision_id FK
    uuid approver_id FK
    uuid decided_by FK
    uuid on_behalf_of FK
    uuid escalated_to FK
  }
  comments {
    uuid id PK
    uuid request_id FK
    uuid author_id FK
  }
  payments {
    uuid id PK
    uuid request_id FK
    uuid invoice_attachment_id FK
    uuid recorded_by FK
  }
  invoice_matches {
    uuid id PK
    uuid attachment_id FK
    uuid request_id FK
    uuid decided_by FK
  }
  audit_log {
    bigserial seq PK
    uuid actor_id FK
    uuid on_behalf_of FK
  }
  outbox {
    uuid id PK
  }
  processed_events {
    text consumer PK
    uuid event_id PK
  }
  dead_letters {
    uuid id PK
  }
  idempotency_keys {
    uuid key PK
    uuid actor_id PK
  }
  notifications {
    uuid id PK
    uuid recipient_id FK
    uuid request_id FK
  }
  action_tokens {
    text token_hash PK
    uuid request_id FK
    uuid step_id FK
    uuid revision_id FK
    uuid user_id FK
  }
  spend_facts {
    uuid request_id PK
  }
  scim_log {
    uuid id PK
  }
  notification_settings {
    int id PK
  }
  demo_tamper {
    int id PK
  }
  read_receipts {
    uuid request_id PK
    uuid user_id PK
  }
  step_escalations {
    uuid step_id PK
    int level PK
    uuid notified_user_id FK
  }
  delegation_endings {
    uuid delegation_id PK
  }
  ai_read_usage {
    text scope PK
    date day PK
  }
  ai_read_events {
    uuid actor_id PK
    uuid idem_key PK
    text sha256 PK
  }
  ai_read_cap_hits {
    uuid actor_id PK
    text scope PK
    date day PK
  }
```

33 tables. The diagram shows keys only. Every column is listed below.

#### sites

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `code` | `text` | unique |
| `name` | `text` |  |
| `country` | `text` |  |
| `currency` | `char(3)` |  |
| `timezone` | `text` |  |
| `lat` | `double` |  |
| `lon` | `double` |  |
| `is_hq` | `boolean` |  |

#### departments

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `code` | `text` | unique |
| `name` | `text` |  |
| `head_user_id` | `uuid` | references users, nullable |

#### users

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `external_id` | `text` | unique, nullable |
| `email` | `text` | unique |
| `display_name` | `text` |  |
| `title` | `text` |  |
| `manager_id` | `uuid` | references users, nullable |
| `department_id` | `uuid` | references departments, nullable |
| `site_id` | `uuid` | references sites, nullable |
| `roles` | `text[]` |  |
| `active` | `boolean` |  |
| `locale` | `text` |  |
| `deprovisioned_at` | `timestamptz` | nullable |
| `created_at` | `timestamptz` |  |
| `updated_at` | `timestamptz` |  |

#### delegation_allowed

| Column | Type | Notes |
|---|---|---|
| `delegator_id` | `uuid` | primary key, references users |
| `delegate_id` | `uuid` | primary key, references users |

#### delegations

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `delegator_id` | `uuid` | references users |
| `delegate_id` | `uuid` | references users |
| `starts_at` | `timestamptz` |  |
| `ends_at` | `timestamptz` |  |
| `reason` | `text` |  |
| `revoked_at` | `timestamptz` | nullable |
| `created_by` | `uuid` | references users |
| `created_at` | `timestamptz` |  |

#### categories

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `code` | `text` | unique |
| `name` | `text` |  |
| `is_it` | `boolean` |  |
| `requires_tag` | `text` | nullable |
| `active` | `boolean` |  |
| `sort` | `int` |  |

#### projects

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `kind` | `text` |  |
| `code` | `text` | unique |
| `name` | `text` |  |
| `owner_id` | `uuid` | references users, nullable |
| `department_id` | `uuid` | references departments, nullable |
| `site_id` | `uuid` | references sites, nullable |
| `budget_usd_minor` | `bigint` | nullable |
| `starts_on` | `date` | nullable |
| `ends_on` | `date` | nullable |
| `status` | `text` |  |

#### policies

| Column | Type | Notes |
|---|---|---|
| `version` | `int` | primary key, nullable |
| `effective_from` | `timestamptz` |  |
| `created_by` | `uuid` | references users, nullable |
| `note` | `text` |  |
| `config` | `jsonb` |  |
| `created_at` | `timestamptz` |  |

#### fx_rates

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `currency` | `char(3)` |  |
| `usd_per_unit` | `numeric(20,10)` |  |
| `as_of` | `date` |  |

#### requests

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `number` | `text` | unique |
| `requester_id` | `uuid` | references users |
| `owner_id` | `uuid` | references users |
| `department_id` | `uuid` | references departments, nullable |
| `site_id` | `uuid` | references sites, nullable |
| `category_id` | `uuid` | references categories |
| `project_id` | `uuid` | references projects, nullable |
| `status` | `text` |  |
| `version` | `int` |  |
| `current_revision_id` | `uuid` | references request_revisions, nullable |
| `approved_revision_id` | `uuid` | references request_revisions, nullable |
| `sensitive` | `boolean` |  |
| `after_the_fact` | `boolean` |  |
| `split_flag` | `boolean` |  |
| `split_of_request_ids` | `uuid[]` |  |
| `recurring` | `boolean` |  |
| `renewal_date` | `date` | nullable |
| `renews_request_id` | `uuid` | references requests, nullable |
| `policy_version` | `int` | references policies, nullable |
| `needed_by` | `date` | nullable |
| `submitted_at` | `timestamptz` | nullable |
| `approved_at` | `timestamptz` | nullable |
| `closed_at` | `timestamptz` | nullable |
| `created_at` | `timestamptz` |  |
| `updated_at` | `timestamptz` |  |
| `replaces_request_id` | `uuid` |  |

#### request_revisions

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `request_id` | `uuid` | references requests |
| `rev_no` | `int` |  |
| `title` | `text` |  |
| `description` | `text` |  |
| `vendor` | `text` |  |
| `amount_minor` | `bigint` |  |
| `currency` | `char(3)` |  |
| `fx_rate` | `numeric(20,10)` |  |
| `amount_usd_minor` | `bigint` |  |
| `term_months` | `int` |  |
| `amount_is_per_month` | `boolean` |  |
| `total_usd_minor` | `bigint` |  |
| `no_quote_reason` | `text` | nullable |
| `quote_attachment_id` | `uuid` | nullable |
| `change_reason` | `text` |  |
| `created_by` | `uuid` | references users |
| `created_at` | `timestamptz` |  |
| `content_hash` | `text` |  |
| `fx_month` | `date` |  |
| `approval_fx_fallback` | `boolean` |  |

#### attachments

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `request_id` | `uuid` | references requests, nullable |
| `kind` | `text` |  |
| `filename` | `text` |  |
| `content_type` | `text` |  |
| `size_bytes` | `bigint` |  |
| `sha256` | `text` |  |
| `storage_key` | `text` |  |
| `extraction` | `jsonb` | nullable |
| `extraction_status` | `text` |  |
| `uploaded_by` | `uuid` | references users |
| `created_at` | `timestamptz` |  |

#### approval_steps

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `request_id` | `uuid` | references requests |
| `revision_id` | `uuid` | references request_revisions |
| `seq` | `int` |  |
| `kind` | `text` |  |
| `approver_id` | `uuid` | references users |
| `status` | `text` |  |
| `skip_reason` | `text` | nullable |
| `decided_by` | `uuid` | references users, nullable |
| `on_behalf_of` | `uuid` | references users, nullable |
| `decided_at` | `timestamptz` | nullable |
| `decision_reason` | `text` | nullable |
| `comment` | `text` | nullable |
| `covers_step_ids` | `uuid[]` |  |
| `activated_at` | `timestamptz` | nullable |
| `due_at` | `timestamptz` | nullable |
| `reminded_at` | `timestamptz` | nullable |
| `escalated_at` | `timestamptz` | nullable |
| `escalated_to` | `uuid` | references users, nullable |

#### comments

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `request_id` | `uuid` | references requests |
| `author_id` | `uuid` | references users |
| `body` | `text` |  |
| `created_at` | `timestamptz` |  |

#### payments

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `request_id` | `uuid` | references requests |
| `invoice_attachment_id` | `uuid` | references attachments, nullable |
| `invoice_ref` | `text` |  |
| `invoice_amount_minor` | `bigint` | nullable |
| `invoice_currency` | `char(3)` | nullable |
| `paid_amount_minor` | `bigint` | nullable |
| `paid_currency` | `char(3)` | nullable |
| `paid_usd_minor` | `bigint` | nullable |
| `paid_at` | `timestamptz` | nullable |
| `recorded_by` | `uuid` | references users, nullable |
| `created_at` | `timestamptz` |  |

#### invoice_matches

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `attachment_id` | `uuid` | references attachments |
| `request_id` | `uuid` | references requests |
| `score` | `numeric(5,4)` |  |
| `reasons` | `jsonb` |  |
| `status` | `text` |  |
| `decided_by` | `uuid` | references users, nullable |
| `created_at` | `timestamptz` |  |

#### audit_log

| Column | Type | Notes |
|---|---|---|
| `seq` | `bigserial` | primary key, nullable |
| `id` | `uuid` |  |
| `ts` | `timestamptz` |  |
| `actor_id` | `uuid` | references users, nullable |
| `actor_role` | `text` | nullable |
| `on_behalf_of` | `uuid` | references users, nullable |
| `action` | `text` |  |
| `entity_type` | `text` |  |
| `entity_id` | `uuid` | nullable |
| `request_id` | `uuid` | nullable |
| `data` | `jsonb` |  |
| `trace_id` | `text` | nullable |
| `prev_hash` | `text` |  |
| `hash` | `text` |  |
| `chain_version` | `smallint` |  |

#### outbox

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `seq` | `bigserial` | unique, nullable |
| `type` | `text` |  |
| `subject` | `text` |  |
| `source` | `text` |  |
| `schema_version` | `int` |  |
| `payload` | `jsonb` |  |
| `traceparent` | `text` | nullable |
| `created_at` | `timestamptz` |  |
| `published_at` | `timestamptz` | nullable |
| `attempts` | `int` |  |
| `last_error` | `text` | nullable |
| `next_attempt_at` | `timestamptz` |  |

#### processed_events

| Column | Type | Notes |
|---|---|---|
| `consumer` | `text` | primary key |
| `event_id` | `uuid` | primary key |
| `processed_at` | `timestamptz` |  |

#### dead_letters

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `consumer` | `text` |  |
| `event_id` | `uuid` |  |
| `event_type` | `text` |  |
| `payload` | `jsonb` |  |
| `error` | `text` |  |
| `attempts` | `int` |  |
| `created_at` | `timestamptz` |  |
| `replayed_at` | `timestamptz` | nullable |
| `replay_attempts` | `int` |  |
| `last_replay_error` | `text` |  |
| `event` | `jsonb` |  |

#### idempotency_keys

| Column | Type | Notes |
|---|---|---|
| `key` | `uuid` | primary key |
| `actor_id` | `uuid` | primary key |
| `route` | `text` |  |
| `request_hash` | `text` |  |
| `status_code` | `int` | nullable |
| `response_body` | `jsonb` | nullable |
| `state` | `text` |  |
| `expires_at` | `timestamptz` |  |
| `created_at` | `timestamptz` |  |

#### notifications

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `event_id` | `uuid` |  |
| `recipient_id` | `uuid` | references users |
| `channel` | `text` |  |
| `kind` | `text` |  |
| `request_id` | `uuid` | references requests, nullable |
| `subject` | `text` |  |
| `body` | `text` |  |
| `payload` | `jsonb` | nullable |
| `status` | `text` |  |
| `attempts` | `int` |  |
| `error` | `text` | nullable |
| `sent_at` | `timestamptz` | nullable |
| `read_at` | `timestamptz` | nullable |
| `created_at` | `timestamptz` |  |
| `next_attempt_at` | `timestamptz` |  |

#### action_tokens

| Column | Type | Notes |
|---|---|---|
| `token_hash` | `text` | primary key, nullable |
| `request_id` | `uuid` | references requests |
| `step_id` | `uuid` | references approval_steps |
| `revision_id` | `uuid` | references request_revisions |
| `user_id` | `uuid` | references users |
| `intent` | `text` |  |
| `expires_at` | `timestamptz` |  |
| `used_at` | `timestamptz` | nullable |

#### spend_facts

| Column | Type | Notes |
|---|---|---|
| `request_id` | `uuid` | primary key, references requests, nullable |
| `status` | `text` |  |
| `department_id` | `uuid` | nullable |
| `site_id` | `uuid` | nullable |
| `project_id` | `uuid` | nullable |
| `project_kind` | `text` | nullable |
| `category_id` | `uuid` | nullable |
| `requester_id` | `uuid` | nullable |
| `sensitive` | `boolean` |  |
| `currency` | `char(3)` |  |
| `total_usd_minor` | `bigint` |  |
| `paid_usd_minor` | `bigint` |  |
| `submitted_at` | `timestamptz` | nullable |
| `approved_at` | `timestamptz` | nullable |
| `paid_at` | `timestamptz` | nullable |
| `month` | `date` | nullable |

#### scim_log

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, nullable |
| `ts` | `timestamptz` |  |
| `operation` | `text` |  |
| `resource` | `text` |  |
| `external_id` | `text` | nullable |
| `result` | `text` |  |
| `detail` | `jsonb` | nullable |

#### notification_settings

| Column | Type | Notes |
|---|---|---|
| `id` | `int` | primary key, nullable |
| `teams_webhook_url` | `text` | nullable |
| `email_from` | `text` |  |
| `smtp_enabled` | `boolean` |  |
| `last_teams_payload` | `jsonb` |  |

#### demo_tamper

| Column | Type | Notes |
|---|---|---|
| `id` | `int` | primary key, nullable |
| `seq` | `bigint` |  |
| `original_summary` | `text` |  |
| `tampered_at` | `timestamptz` |  |

#### read_receipts

| Column | Type | Notes |
|---|---|---|
| `request_id` | `uuid` | primary key, references requests |
| `user_id` | `uuid` | primary key, references users |
| `first_seen_at` | `timestamptz` |  |
| `last_seen_at` | `timestamptz` |  |
| `via` | `text` |  |
| `seen_count` | `int` |  |

#### step_escalations

| Column | Type | Notes |
|---|---|---|
| `step_id` | `uuid` | primary key, references approval_steps |
| `level` | `int` | primary key |
| `notified_user_id` | `uuid` | references users, nullable |
| `at` | `timestamptz` |  |

#### delegation_endings

| Column | Type | Notes |
|---|---|---|
| `delegation_id` | `uuid` | primary key, references delegations, nullable |
| `ended_at` | `timestamptz` |  |

#### ai_read_usage

| Column | Type | Notes |
|---|---|---|
| `scope` | `text` | primary key |
| `day` | `date` | primary key |
| `reads` | `int` |  |

#### ai_read_events

| Column | Type | Notes |
|---|---|---|
| `actor_id` | `uuid` | primary key |
| `idem_key` | `uuid` | primary key |
| `sha256` | `text` | primary key |
| `day` | `date` |  |
| `created_at` | `timestamptz` |  |

#### ai_read_cap_hits

| Column | Type | Notes |
|---|---|---|
| `actor_id` | `uuid` | primary key |
| `scope` | `text` | primary key |
| `day` | `date` | primary key |
| `hits` | `int` |  |
<!-- erd:end -->
