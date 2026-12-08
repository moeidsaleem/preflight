-- Runs once on first init of an empty data volume (docker-entrypoint-initdb.d).
-- Keycloak keeps its tables in their own schema inside the preflight database, so one dump covers both.
-- On an existing volume run it by hand (docs/runbook.md "Keycloak schema").
CREATE SCHEMA IF NOT EXISTS keycloak;
