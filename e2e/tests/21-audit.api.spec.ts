import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";

// Point 21: every action listed with who/when; hash chain verifies; tampering is detected; CSV opens.
let elena: Api;
test.beforeAll(async () => { elena = await Api.as("elena.petrova"); });

test("audit lists actions with who and when, and the chain verifies", async () => {
  const page = (await elena.get("/audit", { limit: 100 })).body;
  const rows = (page.items ?? page) as Json[];
  expect(rows.length).toBeGreaterThan(10);
  for (const r of rows.slice(0, 50)) { expect(r.ts).toBeTruthy(); expect(r.action).toBeTruthy(); expect(r.hash).toMatch(/^[0-9a-f]{64}$/); }
  expect(rows.some((r) => r.actor?.display_name)).toBe(true);
  const v = await elena.get("/audit/verify");
  expect(v.status).toBe(200);
  expect(v.body.ok).toBe(true);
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

test("tampering with a row is detected, and restoring it verifies again", async () => {
  const admin = await Api.as("karim.saleh");
  const t = await admin.post("/demo/tamper-audit");
  expect(t.status, JSON.stringify(t.body)).toBe(200);
  try {
    const v = await elena.get("/audit/verify");
    expect(v.body.ok).toBe(false);
    expect(v.body.first_bad_seq).toBe(t.body.tampered_seq);
  } finally {
    expect((await admin.post("/demo/untamper-audit")).status).toBe(200);
  }
  expect((await elena.get("/audit/verify")).body.ok).toBe(true);
});
