-- +goose Up
-- Platform lane (outbox relay, notifier, jobs, SCIM, projections). Additive only: never edits 00001 objects destructively.

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS next_attempt_at timestamptz;
ALTER TABLE dead_letters ADD COLUMN IF NOT EXISTS replay_attempts int NOT NULL DEFAULT 0;
ALTER TABLE dead_letters ADD COLUMN IF NOT EXISTS last_replay_error text;
ALTER TABLE dead_letters ADD COLUMN IF NOT EXISTS event jsonb;
CREATE UNIQUE INDEX IF NOT EXISTS dead_letters_consumer_event_idx ON dead_letters(consumer, event_id) WHERE replayed_at IS NULL;
ALTER TABLE notification_settings ADD COLUMN IF NOT EXISTS last_teams_payload jsonb;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS next_attempt_at timestamptz;

-- Read receipts: "Daniel opened this 14:02". One row per (request, user); the first open is kept, later opens bump the counter.
CREATE TABLE IF NOT EXISTS read_receipts (
  request_id uuid NOT NULL REFERENCES requests(id),
  user_id uuid NOT NULL REFERENCES users(id),
  first_seen_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  via text NOT NULL CHECK (via IN ('confirm_screen','explicit','email_link','request_view')),
  seen_count int NOT NULL DEFAULT 1,
  PRIMARY KEY (request_id, user_id)
);

-- Escalation ladder per step: level 1 = reminder, 2 = manager or delegate, 3 = COO.
CREATE TABLE IF NOT EXISTS step_escalations (
  step_id uuid NOT NULL REFERENCES approval_steps(id),
  level int NOT NULL CHECK (level BETWEEN 1 AND 3),
  notified_user_id uuid REFERENCES users(id),
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (step_id, level)
);

-- Marker so the delegation-expiry job announces the end of a delegation exactly once.
CREATE TABLE IF NOT EXISTS delegation_endings (
  delegation_id uuid PRIMARY KEY REFERENCES delegations(id),
  ended_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS outbox_subject_idx ON outbox(subject, seq);
CREATE INDEX IF NOT EXISTS notifications_status_idx ON notifications(status, created_at);

-- +goose Down
DROP TABLE IF EXISTS delegation_endings, step_escalations, read_receipts;
ALTER TABLE notifications DROP COLUMN IF EXISTS next_attempt_at;
ALTER TABLE notification_settings DROP COLUMN IF EXISTS last_teams_payload;
DROP INDEX IF EXISTS dead_letters_consumer_event_idx;
ALTER TABLE dead_letters DROP COLUMN IF EXISTS event, DROP COLUMN IF EXISTS last_replay_error, DROP COLUMN IF EXISTS replay_attempts;
ALTER TABLE outbox DROP COLUMN IF EXISTS next_attempt_at;
