#!/bin/sh
# Runs once, on first init of an empty data volume. Creates a separate database + role for Keycloak.
# On an existing volume run the same SQL by hand (see docs/runbook.md "Keycloak database").
set -e
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<SQL
CREATE ROLE keycloak LOGIN PASSWORD '${KEYCLOAK_DB_PASSWORD}';
CREATE DATABASE keycloak OWNER keycloak;
SQL
