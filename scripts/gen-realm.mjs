#!/usr/bin/env node
// Regenerates deploy/keycloak/realm-preflight.json users from docs/demo-users.csv.
// Usage: node scripts/gen-realm.mjs [csv] [out]
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const csvPath = process.argv[2] ?? resolve(root, "docs/demo-users.csv");
const outPath = process.argv[3] ?? resolve(root, "deploy/keycloak/realm-preflight.json");
const template = JSON.parse(readFileSync(resolve(root, "deploy/keycloak/realm-template.json"), "utf8"));
const PASSWORD = process.env.DEMO_PASSWORD ?? "preflight";
const DOMAIN = process.env.DEMO_DOMAIN ?? "orvane.example";

function parseCsv(text) {
  const rows = [];
  let row = [], cell = "", q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) {
      if (c === '"' && text[i + 1] === '"') { cell += '"'; i++; }
      else if (c === '"') q = false;
      else cell += c;
    } else if (c === '"') q = true;
    else if (c === ",") { row.push(cell); cell = ""; }
    else if (c === "\n" || c === "\r") {
      if (c === "\r" && text[i + 1] === "\n") i++;
      row.push(cell); cell = "";
      if (row.some((x) => x !== "")) rows.push(row);
      row = [];
    } else cell += c;
  }
  if (cell !== "" || row.length) { row.push(cell); rows.push(row); }
  const [head, ...body] = rows;
  const idx = Object.fromEntries(head.map((h, i) => [h.trim().toLowerCase(), i]));
  return body.map((r) => Object.fromEntries(Object.keys(idx).map((k) => [k, (r[idx[k]] ?? "").trim()])));
}

const rows = parseCsv(readFileSync(csvPath, "utf8"));
const split = (v) => (v ? v.split(/[|;]/).map((x) => x.trim()).filter(Boolean) : []);
const first = (r) => r.first_name ?? r.firstname ?? "";
const last = (r) => r.last_name ?? r.lastname ?? "";
const handle = (r) => r.username || r.handle || `${first(r)}.${last(r)}`.toLowerCase().replace(/[^a-z.]/g, "");

const groupNames = new Set();
const users = rows.map((r) => {
  const username = handle(r);
  const roles = split(r.roles ?? r.role);
  const groups = [r.department, r.site].filter(Boolean);
  groups.forEach((g) => groupNames.add(g));
  return {
    username,
    email: r.email || `${username}@${DOMAIN}`,
    emailVerified: true,
    enabled: true,
    firstName: first(r),
    lastName: last(r),
    attributes: { title: [r.title ?? ""], department: [r.department ?? ""], site: [r.site ?? ""], manager: [r.manager ?? ""] },
    realmRoles: roles,
    groups: groups.map((g) => `/${g}`),
    credentials: [{ type: "password", value: PASSWORD, temporary: false }],
  };
});

const roleNames = new Set(template.roles.realm.map((x) => x.name));
for (const u of users) for (const r of u.realmRoles) if (!roleNames.has(r)) throw new Error(`unknown role ${r} for ${u.username}`);

template.groups = [...groupNames].sort().map((name) => ({ name, path: `/${name}` }));
template.users = users;
writeFileSync(outPath, JSON.stringify(template, null, 2) + "\n");
console.log(`realm users: ${users.length} -> ${outPath}`);
