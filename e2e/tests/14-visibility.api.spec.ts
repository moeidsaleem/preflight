import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";

// Point 14: requester own, manager team, head department, Nadia/Tom all; sensitive hidden from others.
// Checked at the API (not just the UI): direct GETs by id too.
let env: Env; let lucas: Api, amara: Api, priya: Api, nadia: Api, tom: Api, hassan: Api, fatima: Api, elena: Api;
test.beforeAll(async () => {
  [lucas, amara, priya, nadia, tom, hassan, fatima, elena] = await Promise.all(["lucas.mbeki", "emmanuel.kabila", "priya.nair", "nadia.frost", "tom.becker", "hassan.idris", "fatima.alzaabi", "elena.petrova"].map((h) => Api.as(h)));
  env = await loadEnv(lucas);
});
const ids = async (a: Api, scope?: string) => ((await a.get("/requests", { scope, limit: 200 })).body.items as Json[]).map((r) => r.id);

test("own, team, department, all", async () => {
  const d = await lucas.raise({ title: uniq("Process lab consumables"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(800), currency: "USD" }, term_months: 1, no_quote_reason: "Catalogue." });
  expect(await ids(lucas, "mine")).toContain(d.id);
  expect(await ids(amara, "team"), "manager sees team").toContain(d.id);
  expect(await ids(priya, "department"), "department head sees department").toContain(d.id);
  expect(await ids(nadia, "all")).toContain(d.id);
  expect(await ids(tom, "all")).toContain(d.id);
  expect(await ids(hassan), "an unrelated requester does not").not.toContain(d.id);
  expect((await hassan.get(`/requests/${d.id}`)).status).toBe(404);
});

test("sensitive requests are hidden from everyone except requester, approvers, Finance and the COO", async () => {
  const d = await lucas.raise({ title: uniq("Confidential retention payment"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(1_500), currency: "USD" }, term_months: 1, sensitive: true, no_quote_reason: "Confidential." });
  expect((await lucas.get(`/requests/${d.id}`)).status).toBe(200);
  expect((await tom.get(`/requests/${d.id}`)).status, "Finance sees it").toBe(200);
  expect((await nadia.get(`/requests/${d.id}`)).status, "COO sees it").toBe(200);
  const approver = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
  for (const [name, who] of [["Priya Nair", priya], ["Hassan Idris", hassan], ["Fatima Al Zaabi", fatima], ["Elena Petrova", elena]] as const) {
    if (name === approver) continue;
    const r = await who.get(`/requests/${d.id}`);
    expect(r.status, `${name} must not read a sensitive request`).toBe(404);
    expect(await ids(who, "all")).not.toContain(d.id);
    const q = (await who.get("/requests", { q: "Confidential retention payment", limit: 50 })).body.items as Json[];
    expect(q.map((x) => x.id)).not.toContain(d.id);
  }
  const audit = await elena.get("/audit", { q: d.id, limit: 50 });
  expect(JSON.stringify(audit.body)).not.toContain("Confidential retention payment");
});
