#!/usr/bin/env bash
# Writes docs/demo-users.csv from the seeded local database (the seed is the source of truth),
# then `make realm` turns the CSV into Keycloak users. Needs `make dev` and `make seed` first.
set -euo pipefail
cd "$(dirname "$0")/.."
PSQL=${PSQL:-docker compose -f deploy/compose.dev.yml exec -T postgres psql -U preflight -d preflight}
$PSQL -v ON_ERROR_STOP=1 -c "COPY (
  SELECT split_part(u.email,'@',1) AS username,
         split_part(u.display_name,' ',1) AS first_name,
         NULLIF(substr(u.display_name, length(split_part(u.display_name,' ',1)) + 2), '') AS last_name,
         u.title, COALESCE(d.name,'') AS department, COALESCE(s.code,'') AS site,
         COALESCE(split_part(m.email,'@',1),'') AS manager,
         array_to_string(u.roles,'|') AS roles
  FROM users u LEFT JOIN departments d ON d.id=u.department_id LEFT JOIN sites s ON s.id=u.site_id LEFT JOIN users m ON m.id=u.manager_id
  WHERE u.active ORDER BY (u.roles <> '{requester}') DESC, u.email
) TO STDOUT WITH CSV HEADER" > docs/demo-users.csv
wc -l docs/demo-users.csv
node scripts/gen-realm.mjs
