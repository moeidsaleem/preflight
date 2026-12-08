#!/usr/bin/env sh
# Regenerate deploy/keycloak/realm-preflight.json from docs/demo-users.csv (core's seed emits the same CSV).
set -eu
cd "$(dirname "$0")/.."
exec node scripts/gen-realm.mjs "$@"
