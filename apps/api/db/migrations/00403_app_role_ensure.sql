-- +goose Up
-- 00401 skipped silently when preflight_app did not exist yet, and goose still recorded it as applied; roles created
-- afterwards never got their grants. This migration creates the role if it is missing (no login: deploy/postgres/10-roles.sh
-- sets the password and LOGIN later, idempotently) and applies the same grants again, so the order of "roles" and "app
-- start" no longer matters. If the owner cannot create roles this fails, loudly, instead of skipping.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'preflight_app') THEN
    CREATE ROLE preflight_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
  END IF;
  GRANT USAGE ON SCHEMA public TO preflight_app;
  GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO preflight_app;
  GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO preflight_app;
  REVOKE UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON audit_log FROM preflight_app;
  ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO preflight_app;
  ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO preflight_app;
END $$;
-- +goose StatementEnd

-- +goose Down
SELECT 1;
