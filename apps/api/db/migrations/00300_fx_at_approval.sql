-- +goose Up
-- The exchange rate is kept as it was at submission (fx_rate, amount_usd_minor, total_usd_minor) and, once the revision
-- is approved, the rate on that day is recorded beside it. Additive; nothing existing changes meaning.
ALTER TABLE request_revisions
  ADD COLUMN approval_fx_rate numeric,
  ADD COLUMN approval_amount_usd_minor bigint,
  ADD COLUMN approval_total_usd_minor bigint,
  ADD COLUMN approval_fx_at timestamptz;

-- +goose Down
ALTER TABLE request_revisions
  DROP COLUMN IF EXISTS approval_fx_rate,
  DROP COLUMN IF EXISTS approval_amount_usd_minor,
  DROP COLUMN IF EXISTS approval_total_usd_minor,
  DROP COLUMN IF EXISTS approval_fx_at;
