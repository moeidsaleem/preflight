import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles, approveAll, type Env } from "../lib/world";

// Points 12, 13, 16: trip with four travellers, project roll-up, multi-year contract, split purchase.
let env: Env; let a: Api; let coo: Api;
test.beforeAll(async () => { a = await Api.as("hassan.idris"); coo = await Api.as("nadia.frost"); rememberHandles(await a.users()); env = await loadEnv(a); });

test("12. trip with four travellers: trip total correct; travel threshold differs from COO threshold", async () => {
  const lead = await Api.as("joseph.mwangi");
  const code = "E2E" + Date.now().toString(36).toUpperCase();
  const trip = await lead.post("/projects", { kind: "trip", code, name: uniq("Mining Indaba e2e"), budget_usd_minor: USD(40_000) });
  expect(trip.status, JSON.stringify(trip.body)).toBe(201);
  const travellers = ["hassan.idris", "grace.kimaro", "lucas.mbeki", "leila.haddad"];
  const per = [USD(1_900), USD(1_900), USD(1_900), USD(1_900)]; // each under the 2,000 travel threshold
  const ids: string[] = [];
  for (const [i, h] of travellers.entries()) {
    const t = await Api.as(h);
    const d = await t.raise({ title: uniq(`Indaba travel ${h}`), category_id: cat(env, /^Travel/).id, project_id: trip.body.id, amount: { amount_minor: per[i], currency: "USD" }, term_months: 1, no_quote_reason: "Airline and hotel quoted online." });
    ids.push(d.id);
    expect(d.steps.some((s: Json) => s.kind === "coo" && s.status !== "skipped"), "1,900 is below the travel threshold: no COO step").toBe(false);
  }
  const total = per.reduce((x, y) => x + y, 0);
  await expect.poll(async () => (await coo.get(`/projects/${trip.body.id}`)).body.committed_usd_minor, { message: "trip total is the sum of the four travellers (projection catches up)", timeout: 20_000 }).toBe(total);
  // Nadia 1: travel is 2,000, the general figure 5,000
  const big = await a.raise({ title: uniq("Single business flight"), category_id: cat(env, /^Travel/).id, amount: { amount_minor: USD(2_000), currency: "USD" }, term_months: 1, no_quote_reason: "Airline fare." });
  expect(big.steps.some((s: Json) => s.kind === "coo")).toBe(true);
  const general = await a.raise({ title: uniq("Desk chairs"), category_id: cat(env, /^Facilities/).id, amount: { amount_minor: USD(2_000), currency: "USD" }, term_months: 1, no_quote_reason: "Price list." });
  expect(general.steps.some((s: Json) => s.kind === "coo"), "2,000 outside travel is under 5,000").toBe(false);
});

test("Nadia 2: a subscription is approved once a year on the annual total", async () => {
  const d = await a.raise({ title: uniq("Market data subscription"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(500), currency: "USD" }, amount_is_per_month: true, term_months: 1, recurring: true, no_quote_reason: "List price." });
  expect(d.revision.term_months).toBe(12);
  expect(d.revision.total_usd_minor).toBe(USD(6_000));
  expect(d.steps.some((s: Json) => s.kind === "coo" && s.status !== "skipped")).toBe(true);
  expect(d.renewal_date, "next year's request is reminded").toBeTruthy();
});

test("13. project roll-up answers: what has the finance system cost us in total", async () => {
  const atlas = await a.project("ATLAS");
  const it = cat(env, /^IT and Software/);
  const before = (await coo.get(`/projects/${atlas.id}`)).body;
  const d = await a.raise({ title: uniq("ATLAS integration partner"), category_id: it.id, project_id: atlas.id, amount: { amount_minor: USD(1_000), currency: "USD" }, term_months: 1, no_quote_reason: "Existing partner." });
  await expect.poll(async () => (await coo.get(`/projects/${atlas.id}`)).body.committed_usd_minor - before.committed_usd_minor, { timeout: 20_000 }).toBe(USD(1_000));
  const sum = (await coo.get("/dashboard/summary", { group_by: "project" })).body;
  const row = JSON.stringify(sum);
  expect(row).toMatch(/ATLAS/i);
  expect(d.project?.id ?? d.revision).toBeTruthy();
});

test("16a. a three-year contract counts its full value; monthly price alone is under threshold", async () => {
  const d = await a.raise({ title: uniq("Network managed service, 36 months"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(200), currency: "USD" }, amount_is_per_month: true, term_months: 36, no_quote_reason: "Contract renewal." });
  expect(d.revision.total_usd_minor).toBe(USD(7_200));
  expect(d.steps.some((s: Json) => s.kind === "coo" && s.status !== "skipped")).toBe(true);
});

test("16b. a split purchase is flagged", async () => {
  const mk = (n: number) => a.raise({ title: uniq(`Plant spares lot ${n}`), vendor: "Kolwezi Spares SARL", category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(3_000), currency: "USD" }, term_months: 1, no_quote_reason: "Counter quote." });
  const first = await mk(1);
  const second = await mk(2);
  expect(second.split_flag || (await a.detail(second.id)).split_flag, "same supplier, same requester, inside the split window").toBe(true);
  const preview = await a.post(`/requests/${second.id}/preview-route`);
  expect([200, 409, 422]).toContain(preview.status);
  expect(first.id).not.toBe(second.id);
});
