-- +goose Up
-- The application connects as preflight_app, not as the owner. It may read and write every table except audit_log,
-- where it may only INSERT and SELECT (UPDATE, DELETE and TRUNCATE are revoked; the append-only trigger stays as well).
-- Migrations run as the owner (MIGRATE_DATABASE_URL), so the owner keeps the power to change the schema.
-- The role is created by deploy/postgres/10-roles.sh. Where it does not exist (tests, a bare local database) this is a no-op.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'preflight_app') THEN
    GRANT USAGE ON SCHEMA public TO preflight_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO preflight_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO preflight_app;
    REVOKE UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON audit_log FROM preflight_app;
    -- tables and sequences the owner creates later (later migrations, River) are covered the same way
    ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO preflight_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO preflight_app;
  END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'preflight_app') THEN
    ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM preflight_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM preflight_app;
    REVOKE ALL ON ALL TABLES IN SCHEMA public FROM preflight_app;
    REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM preflight_app;
  END IF;
END $$;
-- +goose StatementEnd
