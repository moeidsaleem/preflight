// Guards the infra hardening: run with `node --test scripts/infra-check.test.mjs` (or `make infra-check`).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const read = (p) => readFileSync(resolve(root, p), "utf8");

const compose = (drop = []) => {
  const env = { ...process.env, POSTGRES_PASSWORD: "x", KEYCLOAK_ADMIN_PASSWORD: "x", GRAFANA_ADMIN_PASSWORD: "x", SESSION_SECRET: "x", SCIM_TOKEN: "x", APP_DB_PASSWORD: "x", KEYCLOAK_DB_PASSWORD: "x", AUDIT_HMAC_KEY: "x", MAILPIT_BASIC_AUTH: "u:p", PREFLIGHT_TAG: "abc1234" };
  for (const k of drop) delete env[k];
  return execFileSync("docker", ["compose", "-f", "deploy/compose.yml", "config"], { cwd: root, env, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
};

test("caddy snippet blocks Keycloak admin and master realm on the auth host", () => {
  const snippet = read("deploy/caddy/Caddyfile.snippet");
  const block = snippet.match(/auth\.preflight\.atrix\.dev \{[\s\S]*?\n\}/)[0];
  assert.match(block, /path[^\n]*\/admin\b[^\n]*\/realms\/master/);
  assert.match(block, /respond @admin 404/);
  assert.ok(block.indexOf("respond @admin") < block.indexOf("reverse_proxy"), "block must precede the proxy");
});

test("realm has brute-force protection with a temporary lockout", () => {
  for (const f of ["deploy/keycloak/realm-template.json", "deploy/keycloak/realm-preflight.json"]) {
    const r = JSON.parse(read(f));
    assert.equal(r.bruteForceProtected, true, f);
    assert.equal(r.permanentLockout, false, f);
    assert.ok(r.failureFactor > 0 && r.failureFactor <= 30, f);
  }
});

test("mailpit UI is behind basic auth, required, and SMTP stays unauthenticated", () => {
  const out = compose();
  assert.match(out, /MP_UI_AUTH: u:p/);
  assert.match(out, /image: preflight-app:abc1234/);
  assert.throws(() => compose(["MAILPIT_BASIC_AUTH"]), /MAILPIT_BASIC_AUTH|user:password/);
  assert.throws(() => compose(["PREFLIGHT_TAG"]), /PREFLIGHT_TAG|commit SHA/);
  assert.match(read("deploy/compose.yml"), /MP_UI_AUTH: \$\{MAILPIT_BASIC_AUTH:\?/);
  assert.doesNotMatch(read("deploy/compose.yml"), /MP_SMTP_AUTH:|MP_SMTP_AUTH_ACCEPT_ANY: "0"/);
  assert.match(read("deploy/.env.example"), /^MAILPIT_BASIC_AUTH=reviewer:preflight-inbox$/m);
  assert.match(read("docs/demo.md"), /`reviewer`[^\n]*`preflight-inbox`/);
});

test("images are tagged by commit only: PREFLIGHT_TAG required, no latest anywhere", () => {
  const c = read("deploy/compose.yml");
  assert.match(c, /\$\{PREFLIGHT_TAG:\?/);
  assert.doesNotMatch(c, /PREFLIGHT_TAG:-/);
  assert.doesNotMatch(read("deploy/.env.example"), /PREFLIGHT_TAG=latest/);
  const d = read("scripts/deploy.sh");
  assert.doesNotMatch(d, /preflight-app:latest/);
  assert.match(d, /latest\|dev/);
});

test("builds use frozen lockfiles and verify Go modules", () => {
  for (const f of ["deploy/Dockerfile", ".github/workflows/ci.yml", "Makefile"]) {
    assert.doesNotMatch(read(f), /frozen-lockfile=false/, f);
  }
  assert.match(read("deploy/Dockerfile"), /go mod download && go mod verify/);
  assert.doesNotMatch(read(".github/workflows/ci.yml") + read("Makefile"), /govulncheck@latest/);
});

test(".env.example no longer claims an env_file", () => {
  assert.doesNotMatch(read("deploy/.env.example"), /via env_file/);
  assert.doesNotMatch(read("deploy/compose.yml"), /^\s*env_file:/m);
});

test('the live upgrade stops the old app before it starts the new one', () => {
  const s = readFileSync(new URL('./upgrade-live.sh', import.meta.url), 'utf8')
  const stop = s.indexOf('$COMPOSE stop app')
  assert.ok(stop > 0 && stop < s.indexOf('$COMPOSE up -d --no-deps app mailpit'), 'version 1 must not serve beside version 2')
})
