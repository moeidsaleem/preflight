import { test, expect } from "@playwright/test";
import { execSync } from "node:child_process";
import { Api, type Json } from "../lib/api";
import { IS_LIVE } from "../lib/env";

// Point 21: every action listed with who/when; hash chain verifies; tampering is detected; CSV opens.
let elena: Api;
test.beforeAll(async () => { elena = await Api.as("elena.petrova"); });

test("audit lists actions with who and when, and the chain verifies", async () => {
  const page = (await elena.get("/audit", { limit: 100 })).body;
  const rows = (page.items ?? page) as Json[];
  expect(rows.length).toBeGreaterThan(10);
  for (const r of rows.slice(0, 50)) { expect(r.ts).toBeTruthy(); expect(r.action).toBeTruthy(); expect(r.hash).toMatch(/^[0-9a-f]{64}$/); }
  expect(rows.some((r) => r.actor?.display_name)).toBe(true);
  const v = await elena.post("/audit/verify");
  expect(v.status).toBe(200);
  expect(v.body.ok ?? v.body.valid).toBe(true);
});

test("CSV export opens as a table", async () => {
  const r = await elena.get("/audit/export.csv");
  expect(r.status).toBe(200);
  const csv = String(r.body);
  const lines = csv.trim().split(/\r?\n/);
  expect(lines[0].toLowerCase()).toMatch(/seq.*(ts|time).*action/);
  expect(lines.length).toBeGreaterThan(10);
  expect(r.headers.get("content-type")).toMatch(/csv/);
});

test("staff cannot read the audit log", async () => {
  expect((await (await Api.as("grace.kimaro")).get("/audit")).status).toBe(403);
});

test("tampering with a row is detected", async () => {
  test.skip(IS_LIVE && !process.env.TAMPER_CMD, "needs DB access: set TAMPER_CMD for the live box (see docs/runbook.md)");
  const cmd = process.env.TAMPER_CMD ?? `docker compose -f deploy/compose.dev.yml exec -T postgres psql -U preflight -d preflight -c`;
  const seq = ((await elena.get("/audit", { limit: 5 })).body.items as Json[])[3].seq;
  const run = (sql: string) => execSync(`${cmd} "${sql}"`, { cwd: new URL("../../", import.meta.url).pathname, stdio: "pipe" }).toString();
  try {
    run(`ALTER TABLE audit_log DISABLE TRIGGER USER; UPDATE audit_log SET data = jsonb_set(data, '{tampered}', 'true') WHERE seq = ${seq}; ALTER TABLE audit_log ENABLE TRIGGER USER;`);
    const v = await elena.post("/audit/verify");
    expect(v.body.ok ?? v.body.valid).toBe(false);
    expect(JSON.stringify(v.body)).toContain(String(seq));
  } finally {
    run(`ALTER TABLE audit_log DISABLE TRIGGER USER; UPDATE audit_log SET data = data - 'tampered' WHERE seq = ${seq}; ALTER TABLE audit_log ENABLE TRIGGER USER;`);
  }
  expect(((await elena.post("/audit/verify")).body.ok ?? true)).toBe(true);
});
