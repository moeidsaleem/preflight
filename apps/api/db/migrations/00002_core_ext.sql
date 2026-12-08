-- +goose Up
-- Additive changes on top of 00001_core (core worker). Nothing here removes or renames a 00001 column.

ALTER TABLE requests
  ADD COLUMN rejection_reason text,
  ADD COLUMN after_the_fact_reason text,
  ADD COLUMN withdrawn_reason text,
  ADD COLUMN cancelled_reason text,
  ADD COLUMN renewal_lead_days int NOT NULL DEFAULT 30,
  ADD COLUMN renewal_request_id uuid REFERENCES requests(id);

ALTER TABLE request_revisions
  ADD COLUMN kind text NOT NULL DEFAULT 'original' CHECK (kind IN ('original','edit','decrease','within_tolerance','above_tolerance')),
  ADD COLUMN status text NOT NULL DEFAULT 'current' CHECK (status IN ('current','pending_ack','pending_approval','superseded','rejected','withdrawn')),
  ADD COLUMN delta_bps int,
  ADD COLUMN ack_required boolean NOT NULL DEFAULT false,
  ADD COLUMN ack_by uuid REFERENCES users(id),
  ADD COLUMN ack_at timestamptz;

ALTER TABLE approval_steps
  ADD COLUMN why text NOT NULL DEFAULT '',
  ADD COLUMN read_at timestamptz,
  ADD COLUMN substituted_for uuid REFERENCES users(id),
  ADD COLUMN decided_revision_hash text,
  ADD COLUMN reminder_count int NOT NULL DEFAULT 0;

ALTER TABLE audit_log
  ADD COLUMN summary text NOT NULL DEFAULT '',
  ADD COLUMN actor_label text NOT NULL DEFAULT '';

CREATE INDEX audit_ts_idx ON audit_log(ts);
CREATE INDEX steps_request_idx ON approval_steps(request_id, revision_id);
CREATE INDEX delegations_delegate_idx ON delegations(delegate_id, ends_at);

-- True when viewer sits anywhere above requester in the reporting line.
-- +goose StatementBegin
CREATE FUNCTION pf_in_chain(requester uuid, viewer uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  WITH RECURSIVE up(id, manager_id, depth) AS (
    SELECT id, manager_id, 0 FROM users WHERE id = requester
    UNION ALL
    SELECT u.id, u.manager_id, up.depth + 1 FROM users u JOIN up ON u.id = up.manager_id WHERE up.depth < 20
  )
  SELECT EXISTS (SELECT 1 FROM up WHERE manager_id = viewer)
$$;
-- +goose StatementEnd

-- One row per request with the revision that counts (approved one if there is one, else the latest).
CREATE VIEW request_facts AS
SELECT r.id, r.number, r.status, r.requester_id, r.owner_id, r.department_id, r.site_id, r.category_id, r.project_id,
       r.sensitive, r.split_flag, r.after_the_fact, r.recurring, r.submitted_at, r.approved_at, r.created_at, r.updated_at,
       er.id AS rev_id, er.title, er.vendor, er.amount_minor, er.currency, er.amount_usd_minor, er.total_usd_minor, er.term_months,
       COALESCE(p.paid_usd_minor, 0) AS paid_usd_minor, p.paid_at
FROM requests r
JOIN request_revisions er ON er.id = COALESCE(r.approved_revision_id, r.current_revision_id)
LEFT JOIN LATERAL (
  SELECT paid_usd_minor, paid_at FROM payments WHERE request_id = r.id AND paid_at IS NOT NULL ORDER BY created_at DESC LIMIT 1
) p ON true;

-- +goose Down
DROP VIEW IF EXISTS request_facts;
DROP FUNCTION IF EXISTS pf_in_chain(uuid, uuid);
ALTER TABLE audit_log DROP COLUMN summary, DROP COLUMN actor_label;
ALTER TABLE approval_steps DROP COLUMN why, DROP COLUMN read_at, DROP COLUMN substituted_for, DROP COLUMN decided_revision_hash, DROP COLUMN reminder_count;
ALTER TABLE request_revisions DROP COLUMN kind, DROP COLUMN status, DROP COLUMN delta_bps, DROP COLUMN ack_required, DROP COLUMN ack_by, DROP COLUMN ack_at;
ALTER TABLE requests DROP COLUMN rejection_reason, DROP COLUMN after_the_fact_reason, DROP COLUMN withdrawn_reason, DROP COLUMN cancelled_reason, DROP COLUMN renewal_lead_days, DROP COLUMN renewal_request_id;
