-- +goose Up
-- Preflight core schema. Money is integer minor units + ISO 4217 code. Never floats.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE sites (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  country text NOT NULL,
  currency char(3) NOT NULL,
  timezone text NOT NULL DEFAULT 'Asia/Dubai',
  lat double precision NOT NULL DEFAULT 0,
  lon double precision NOT NULL DEFAULT 0,
  is_hq boolean NOT NULL DEFAULT false
);

CREATE TABLE departments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  head_user_id uuid
);

-- roles: requester (implicit), manager, dept_head, it_approver, coo, finance, admin, auditor
CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  external_id text UNIQUE,            -- SCIM externalId / OIDC sub
  email text NOT NULL UNIQUE,
  display_name text NOT NULL,
  title text NOT NULL DEFAULT '',
  manager_id uuid REFERENCES users(id),
  department_id uuid REFERENCES departments(id),
  site_id uuid REFERENCES sites(id),
  roles text[] NOT NULL DEFAULT '{}',
  active boolean NOT NULL DEFAULT true,
  locale text NOT NULL DEFAULT 'en',
  deprovisioned_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE departments ADD CONSTRAINT departments_head_fk FOREIGN KEY (head_user_id) REFERENCES users(id);
CREATE INDEX users_manager_idx ON users(manager_id);
CREATE INDEX users_department_idx ON users(department_id);

CREATE TABLE delegation_allowed (          -- who may cover for whom ("not just anyone")
  delegator_id uuid NOT NULL REFERENCES users(id),
  delegate_id uuid NOT NULL REFERENCES users(id),
  PRIMARY KEY (delegator_id, delegate_id)
);

CREATE TABLE delegations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  delegator_id uuid NOT NULL REFERENCES users(id),
  delegate_id uuid NOT NULL REFERENCES users(id),
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  reason text NOT NULL DEFAULT '',
  revoked_at timestamptz,
  created_by uuid NOT NULL REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at),
  CHECK (delegator_id <> delegate_id)
);

CREATE TABLE categories (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  is_it boolean NOT NULL DEFAULT false,     -- IT approver reviews every request, any amount
  requires_tag text CHECK (requires_tag IN ('project','trip')),
  active boolean NOT NULL DEFAULT true,
  sort int NOT NULL DEFAULT 0
);

CREATE TABLE projects (                      -- projects AND trips
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind text NOT NULL CHECK (kind IN ('project','trip')),
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  owner_id uuid REFERENCES users(id),
  department_id uuid REFERENCES departments(id),
  site_id uuid REFERENCES sites(id),
  budget_usd_minor bigint,
  starts_on date,
  ends_on date,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','closed'))
);

-- Versioned policy. Each request records the version used. Active = highest version with effective_from <= now().
CREATE TABLE policies (
  version int PRIMARY KEY,
  effective_from timestamptz NOT NULL DEFAULT now(),
  created_by uuid REFERENCES users(id),
  note text NOT NULL DEFAULT '',
  -- {"coo_threshold_usd_minor":500000,"travel_threshold_usd_minor":1000000,
  --  "revision_tolerance_pct":10,"split_window_days":30,"reminder_hours":24,"escalation_hours":48,
  --  "hold_to_confirm_usd_minor":500000, "quote_required":true}
  config jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_rates (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  currency char(3) NOT NULL,
  usd_per_unit numeric(20,10) NOT NULL,     -- 1 unit of currency = usd_per_unit USD
  as_of date NOT NULL,
  UNIQUE (currency, as_of)
);

CREATE SEQUENCE request_number_seq START 1001;

CREATE TABLE requests (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  number text NOT NULL UNIQUE DEFAULT ('PF-' || nextval('request_number_seq')),
  requester_id uuid NOT NULL REFERENCES users(id),
  owner_id uuid NOT NULL REFERENCES users(id),     -- differs from requester after leaver handover
  department_id uuid REFERENCES departments(id),
  site_id uuid REFERENCES sites(id),
  category_id uuid NOT NULL REFERENCES categories(id),
  project_id uuid REFERENCES projects(id),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN
    ('draft','submitted','in_review','changes_requested','approved','revision_pending','invoiced','paid','closed','rejected','withdrawn','cancelled')),
  version int NOT NULL DEFAULT 1,                  -- optimistic concurrency (If-Match)
  current_revision_id uuid,                        -- FK added below
  approved_revision_id uuid,
  sensitive boolean NOT NULL DEFAULT false,
  after_the_fact boolean NOT NULL DEFAULT false,
  split_flag boolean NOT NULL DEFAULT false,
  split_of_request_ids uuid[] NOT NULL DEFAULT '{}',
  recurring boolean NOT NULL DEFAULT false,
  renewal_date date,
  renews_request_id uuid REFERENCES requests(id),
  policy_version int REFERENCES policies(version),
  needed_by date,
  submitted_at timestamptz,
  approved_at timestamptz,
  closed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX requests_requester_idx ON requests(requester_id);
CREATE INDEX requests_status_idx ON requests(status);
CREATE INDEX requests_project_idx ON requests(project_id);

CREATE TABLE request_revisions (                   -- every revision kept
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid NOT NULL REFERENCES requests(id),
  rev_no int NOT NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  vendor text NOT NULL DEFAULT '',
  amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
  currency char(3) NOT NULL,
  fx_rate numeric(20,10) NOT NULL,                 -- locked at submission of this revision
  amount_usd_minor bigint NOT NULL,                -- of the amount as entered
  term_months int NOT NULL DEFAULT 1,              -- 1 = one-off; >1 = commitment over term
  amount_is_per_month boolean NOT NULL DEFAULT false,
  total_usd_minor bigint NOT NULL,                 -- full commitment, drives thresholds
  no_quote_reason text,
  quote_attachment_id uuid,
  change_reason text NOT NULL DEFAULT '',
  created_by uuid NOT NULL REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  content_hash text NOT NULL,                      -- sha256 of canonical content; approvals bind to it
  UNIQUE (request_id, rev_no)
);
ALTER TABLE requests ADD CONSTRAINT requests_current_rev_fk FOREIGN KEY (current_revision_id) REFERENCES request_revisions(id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE requests ADD CONSTRAINT requests_approved_rev_fk FOREIGN KEY (approved_revision_id) REFERENCES request_revisions(id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE attachments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid REFERENCES requests(id),
  kind text NOT NULL CHECK (kind IN ('quote','invoice','other')),
  filename text NOT NULL,
  content_type text NOT NULL,
  size_bytes bigint NOT NULL,
  sha256 text NOT NULL,
  storage_key text NOT NULL,
  extraction jsonb,                                -- AI result: {supplier,amount_minor,currency,dates,line_items,confidence,model}
  extraction_status text NOT NULL DEFAULT 'none' CHECK (extraction_status IN ('none','pending','done','failed','disabled')),
  uploaded_by uuid NOT NULL REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attachments_request_idx ON attachments(request_id);

-- One row per approval step per revision cycle.
CREATE TABLE approval_steps (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid NOT NULL REFERENCES requests(id),
  revision_id uuid NOT NULL REFERENCES request_revisions(id),
  seq int NOT NULL,
  kind text NOT NULL CHECK (kind IN ('line_manager','dept_head','it','coo','finance_ack')),
  approver_id uuid NOT NULL REFERENCES users(id),
  status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting','pending','approved','rejected','skipped','superseded')),
  skip_reason text,
  decided_by uuid REFERENCES users(id),
  on_behalf_of uuid REFERENCES users(id),          -- set when a delegate decided
  decided_at timestamptz,
  decision_reason text,                            -- required when rejected
  comment text,
  covers_step_ids uuid[] NOT NULL DEFAULT '{}',    -- same approver in consecutive steps: one approval covers both
  activated_at timestamptz,
  due_at timestamptz,
  reminded_at timestamptz,
  escalated_at timestamptz,
  escalated_to uuid REFERENCES users(id),
  UNIQUE (request_id, revision_id, seq)
);
CREATE INDEX steps_approver_idx ON approval_steps(approver_id, status);

CREATE TABLE comments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid NOT NULL REFERENCES requests(id),
  author_id uuid NOT NULL REFERENCES users(id),
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  request_id uuid NOT NULL REFERENCES requests(id),
  invoice_attachment_id uuid REFERENCES attachments(id),
  invoice_ref text NOT NULL,
  invoice_amount_minor bigint,
  invoice_currency char(3),
  paid_amount_minor bigint,
  paid_currency char(3),
  paid_usd_minor bigint,
  paid_at timestamptz,
  recorded_by uuid REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invoice_matches (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  attachment_id uuid NOT NULL REFERENCES attachments(id),
  request_id uuid NOT NULL REFERENCES requests(id),
  score numeric(5,4) NOT NULL,
  reasons jsonb NOT NULL DEFAULT '[]',
  status text NOT NULL DEFAULT 'suggested' CHECK (status IN ('suggested','confirmed','rejected')),
  decided_by uuid REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (attachment_id, request_id)
);

-- Append-only, hash-chained audit log. Written synchronously in the command transaction.
CREATE TABLE audit_log (
  seq bigserial PRIMARY KEY,
  id uuid NOT NULL DEFAULT gen_random_uuid(),
  ts timestamptz NOT NULL DEFAULT now(),
  actor_id uuid REFERENCES users(id),
  actor_role text,
  on_behalf_of uuid REFERENCES users(id),
  action text NOT NULL,                   -- e.g. request.submitted, step.approved, policy.created
  entity_type text NOT NULL,
  entity_id uuid,
  request_id uuid,
  data jsonb NOT NULL DEFAULT '{}',       -- field diffs, reasons, revision hash
  trace_id text,
  prev_hash text NOT NULL,
  hash text NOT NULL                      -- sha256(prev_hash || canonical(row fields))
);
CREATE INDEX audit_request_idx ON audit_log(request_id);
CREATE INDEX audit_actor_idx ON audit_log(actor_id);

-- +goose StatementBegin
CREATE FUNCTION audit_log_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'audit_log is append-only'; END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_log_no_update BEFORE UPDATE OR DELETE ON audit_log FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log FOR EACH STATEMENT EXECUTE FUNCTION audit_log_immutable();

-- Transactional outbox -> NATS JetStream (or postgres-only mode: consumers poll this table).
CREATE TABLE outbox (
  id uuid PRIMARY KEY,                    -- CloudEvent id (UUIDv7)
  seq bigserial UNIQUE,
  type text NOT NULL,                     -- com.orvane.preflight.request.submitted.v1
  subject text NOT NULL,                  -- request id (ordering key)
  source text NOT NULL DEFAULT '/preflight',
  schema_version int NOT NULL DEFAULT 1,
  payload jsonb NOT NULL,
  traceparent text,
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  attempts int NOT NULL DEFAULT 0,
  last_error text
);
CREATE INDEX outbox_unpublished_idx ON outbox(seq) WHERE published_at IS NULL;

CREATE TABLE processed_events (
  consumer text NOT NULL,
  event_id uuid NOT NULL,
  processed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);

CREATE TABLE dead_letters (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  consumer text NOT NULL,
  event_id uuid NOT NULL,
  event_type text NOT NULL,
  payload jsonb NOT NULL,
  error text NOT NULL,
  attempts int NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  replayed_at timestamptz
);

CREATE TABLE idempotency_keys (
  key uuid NOT NULL,
  actor_id uuid NOT NULL,
  route text NOT NULL,
  request_hash text NOT NULL,
  status_code int,
  response_body jsonb,
  state text NOT NULL DEFAULT 'running' CHECK (state IN ('running','done')),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '24 hours',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (key, actor_id)
);

CREATE TABLE notifications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id uuid NOT NULL,
  recipient_id uuid NOT NULL REFERENCES users(id),
  channel text NOT NULL CHECK (channel IN ('email','teams','inapp')),
  kind text NOT NULL,                      -- approval_requested, reminder, escalation, decided, ...
  request_id uuid REFERENCES requests(id),
  subject text NOT NULL,
  body text NOT NULL,
  payload jsonb,                           -- teams adaptive card
  status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sent','failed','read')),
  attempts int NOT NULL DEFAULT 0,
  error text,
  sent_at timestamptz,
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (event_id, recipient_id, channel, kind)
);
CREATE INDEX notifications_recipient_idx ON notifications(recipient_id, created_at DESC);

-- Single-use, revision-bound tokens for email deep links. A link opens a confirm screen; it never acts on GET.
CREATE TABLE action_tokens (
  token_hash text PRIMARY KEY,
  request_id uuid NOT NULL REFERENCES requests(id),
  step_id uuid NOT NULL REFERENCES approval_steps(id),
  revision_id uuid NOT NULL REFERENCES request_revisions(id),
  user_id uuid NOT NULL REFERENCES users(id),
  intent text NOT NULL CHECK (intent IN ('open','approve','reject')),
  expires_at timestamptz NOT NULL,
  used_at timestamptz
);

-- Projection for dashboards (CQRS-lite). Rebuilt from the event log by the projector.
CREATE TABLE spend_facts (
  request_id uuid PRIMARY KEY REFERENCES requests(id),
  status text NOT NULL,
  department_id uuid,
  site_id uuid,
  project_id uuid,
  project_kind text,
  category_id uuid,
  requester_id uuid,
  sensitive boolean NOT NULL DEFAULT false,
  currency char(3) NOT NULL,
  total_usd_minor bigint NOT NULL,
  paid_usd_minor bigint NOT NULL DEFAULT 0,
  submitted_at timestamptz,
  approved_at timestamptz,
  paid_at timestamptz,
  month date
);
CREATE INDEX spend_facts_month_idx ON spend_facts(month);

CREATE TABLE scim_log (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  ts timestamptz NOT NULL DEFAULT now(),
  operation text NOT NULL,
  resource text NOT NULL,
  external_id text,
  result text NOT NULL,
  detail jsonb
);

CREATE TABLE notification_settings (       -- singleton row
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  teams_webhook_url text,
  email_from text NOT NULL DEFAULT 'preflight@orvane.example',
  smtp_enabled boolean NOT NULL DEFAULT true
);
INSERT INTO notification_settings (id) VALUES (1);

-- +goose Down
DROP TABLE IF EXISTS notification_settings, scim_log, spend_facts, action_tokens, notifications, idempotency_keys, dead_letters, processed_events, outbox, audit_log, invoice_matches, payments, comments, approval_steps, attachments, request_revisions, requests, fx_rates, policies, projects, categories, delegations, delegation_allowed, users, departments, sites CASCADE;
DROP SEQUENCE IF EXISTS request_number_seq;
DROP FUNCTION IF EXISTS audit_log_immutable();
