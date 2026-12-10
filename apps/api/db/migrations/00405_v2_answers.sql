-- +goose Up
-- v2. A request that needs a higher amount is a new request linked to the old one; the exchange rate locked on a
-- revision remembers which month-end it came from. Additive only: nothing already decided is touched. The policy and
-- role changes are applied by the application at start-up, so that they appear in the audit chain (app/upgrade.go).
ALTER TABLE requests ADD COLUMN replaces_request_id uuid REFERENCES requests(id);
CREATE INDEX requests_replaces_idx ON requests(replaces_request_id) WHERE replaces_request_id IS NOT NULL;
ALTER TABLE request_revisions ADD COLUMN fx_month date;

-- +goose Down
DROP INDEX IF EXISTS requests_replaces_idx;
ALTER TABLE requests DROP COLUMN IF EXISTS replaces_request_id;
ALTER TABLE request_revisions DROP COLUMN IF EXISTS fx_month;
