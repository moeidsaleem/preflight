-- +goose Up
-- Rows written before AUDIT_HMAC_KEY existed carry version 1 (unkeyed SHA-256). New rows carry version 2 (HMAC-SHA256).
-- Nothing is rewritten: the append-only rule holds for the migration too.
ALTER TABLE audit_log ADD COLUMN chain_version smallint NOT NULL DEFAULT 1 CHECK (chain_version IN (1, 2));
-- The live tamper demo is gone (scripts/audit-tamper-demo.sh replaces it on a local stack).
DROP TABLE IF EXISTS demo_tamper;

-- +goose Down
ALTER TABLE audit_log DROP COLUMN IF EXISTS chain_version;
