#!/bin/sh
# Creates the least-privilege database roles. Runs once on first init of an empty data volume
# (docker-entrypoint-initdb.d) and is safe to run again by hand on an existing volume (docs/runbook.md "Database roles").
#   $POSTGRES_USER      owner. Runs migrations (MIGRATE_DATABASE_URL). Never used by the running app.
#   preflight_app       the app. Reads and writes the tables; on audit_log it may only INSERT and SELECT
#                       (the grants themselves come from migration 00401, which also covers tables created later).
#   keycloak            Keycloak. Owns the `keycloak` schema and has no table privileges on the app's tables.
set -eu
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD is required}"
: "${KEYCLOAK_DB_PASSWORD:?KEYCLOAK_DB_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -v app_pw="$APP_DB_PASSWORD" -v kc_pw="$KEYCLOAK_DB_PASSWORD" -v dbname="$POSTGRES_DB" <<'SQL'
SELECT format('CREATE ROLE preflight_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', :'app_pw')
  WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'preflight_app') \gexec
SELECT format('ALTER ROLE preflight_app LOGIN NOSUPERUSER PASSWORD %L', :'app_pw') \gexec
SELECT format('CREATE ROLE keycloak LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', :'kc_pw')
  WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'keycloak') \gexec
SELECT format('ALTER ROLE keycloak LOGIN NOSUPERUSER PASSWORD %L', :'kc_pw') \gexec

SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', :'dbname') \gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO preflight_app, keycloak', :'dbname') \gexec

-- Keycloak keeps its tables in their own schema inside this database, so one dump covers both.
CREATE SCHEMA IF NOT EXISTS keycloak;
ALTER SCHEMA keycloak OWNER TO keycloak;
DO $$
DECLARE r record;
BEGIN
  FOR r IN SELECT c.relname, c.relkind FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
           WHERE n.nspname = 'keycloak' AND c.relkind IN ('r', 'p', 'v', 'm', 'S') LOOP
    IF r.relkind = 'S' THEN
      EXECUTE format('ALTER SEQUENCE keycloak.%I OWNER TO keycloak', r.relname);
    ELSIF r.relkind IN ('v', 'm') THEN
      EXECUTE format('ALTER VIEW keycloak.%I OWNER TO keycloak', r.relname);
    ELSE
      EXECUTE format('ALTER TABLE keycloak.%I OWNER TO keycloak', r.relname);
    END IF;
  END LOOP;
END $$;
REVOKE ALL ON SCHEMA keycloak FROM PUBLIC, preflight_app;
SQL
