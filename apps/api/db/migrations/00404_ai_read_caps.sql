-- +goose Up
-- Daily caps on AI reads of quotes and invoices (docs/ai.md). One counter row per scope per UTC day: scope is
-- 'user:<uuid>' or 'global'. The cap is enforced by one atomic upsert, so parallel requests cannot pass it.
CREATE TABLE ai_read_usage (
  scope text NOT NULL,
  day date NOT NULL,
  reads int NOT NULL DEFAULT 0 CHECK (reads >= 0),
  PRIMARY KEY (scope, day)
);

-- One row per counted read that carried an Idempotency-Key, so a retried upload is not counted twice,
-- even when the first attempt failed after the provider was called. The file's sha256 is part of the key: the same
-- Idempotency-Key with a different file is a different read and is counted.
CREATE TABLE ai_read_events (
  actor_id uuid NOT NULL,
  idem_key uuid NOT NULL,
  sha256 text NOT NULL,
  day date NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (actor_id, idem_key, sha256)
);
CREATE INDEX ai_read_events_day_idx ON ai_read_events (day);

-- How often each person (scope 'user') or the whole service (scope 'global') was turned away on a day.
-- Only the first refusal of a day per person and scope is written to the audit log; this keeps the count.
CREATE TABLE ai_read_cap_hits (
  actor_id uuid NOT NULL,
  scope text NOT NULL CHECK (scope IN ('user','global')),
  day date NOT NULL,
  hits int NOT NULL DEFAULT 0,
  PRIMARY KEY (actor_id, scope, day)
);

-- +goose Down
DROP TABLE IF EXISTS ai_read_cap_hits, ai_read_events, ai_read_usage;
