import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, approveAll, rememberHandles, USD, type Env } from "../lib/world";

// Points 9 and 10 (API half): revisions after approval, stale versions, idempotent retries.
let env: Env; let req: Api, fin: Api;
test.beforeAll(async () => {
  [req, fin] = await Promise.all([Api.as("grace.kimaro"), Api.as("tom.becker")]);
  rememberHandles(await req.users());
  env = await loadEnv(req);
});

async function approvedRequest(title: string, usd: number): Promise<Json> {
  const d = await req.raise({ title: uniq(title), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(usd), currency: "USD" }, term_months: 1, no_quote_reason: "Fixed fee letter." });
  const done = await approveAll(req, d.id);
  expect(done.status).toBe("approved");
  return done;
}

test("Nadia 3: any increase after approval is blocked and becomes a new linked request", async () => {
  const d = await approvedRequest("Customs broker retainer", 3_000);
  const r = await req.post(`/requests/${d.id}/revisions`, { amount: { amount_minor: USD(3_001), currency: "USD" }, term_months: 1, change_reason: "Added one shipment" }, { ifMatch: d.version });
  expect(r.status, JSON.stringify(r.body)).toBe(409);
  expect(r.body.type).toBe("new_request_required");
  const next = await req.post(`/requests/${d.id}/follow-up`);
  expect(next.status, JSON.stringify(next.body)).toBe(201);
  expect(next.body.replaces.id).toBe(d.id);
  const body = { title: next.body.title, category_id: next.body.category.id, amount: { amount_minor: USD(3_600), currency: "USD" }, term_months: 1, no_quote_reason: "Updated fee letter." };
  const edited = await req.req("PATCH", `/requests/${next.body.id}`, { body, ifMatch: next.body.version });
  expect(edited.status, JSON.stringify(edited.body)).toBe(200);
  expect((await req.post(`/requests/${next.body.id}/submit`, undefined, { ifMatch: edited.body.version })).status).toBe(200);
  expect((await req.detail(d.id)).status, "the old approval stands meanwhile").toBe("approved");
  expect((await approveAll(req, next.body.id)).status).toBe("approved");
  const old = await req.detail(d.id);
  expect(old.status).toBe("cancelled");
  expect(old.replaced_by.id).toBe(next.body.id);
});

test("Nadia 3: a decrease is allowed and recorded", async () => {
  const dec = await approvedRequest("Translation services", 2_000);
  const r2 = await req.post(`/requests/${dec.id}/revisions`, { amount: { amount_minor: USD(1_500), currency: "USD" }, term_months: 1, change_reason: "Smaller scope" }, { ifMatch: dec.version });
  expect(r2.status, JSON.stringify(r2.body)).toBe(200);
  expect(r2.body.status).toBe("approved");
  expect(r2.body.revisions.length).toBe(2);
  const diff = await req.get(`/requests/${dec.id}/revisions/diff`, { from: 1, to: 2 });
  expect(diff.body.classification).toBe("decrease");
  expect(diff.body.changes.some((c: Json) => /amount/i.test(c.field))).toBe(true);
});

test("9c. approving a stale version fails with 412", async () => {
  const d = await req.raise({ title: uniq("Soil sampling campaign"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(2_000), currency: "USD" }, term_months: 1, no_quote_reason: "Lab price list." });
  const pending = d.steps.find((s: Json) => s.status === "pending");
  const mgr = await Api.as((await req.users()).find((u) => u.display_name === pending.approver.display_name)!.email.split("@")[0]);
  const card = await mgr.cardFor(d.id);
  expect(card).toBeTruthy();
  // The requester changes the amount while the approver is looking at the old card.
  const chg = await req.post(`/requests/${d.id}/revisions`, { amount: { amount_minor: USD(2_100), currency: "USD" }, term_months: 1, change_reason: "Added a borehole" }, { ifMatch: d.version });
  if (chg.status === 200) {
    const stale = await mgr.post(`/approvals/${card!.step.id}/approve`, { revision_hash: card!.request.revision.content_hash, confirm_hold: true }, { ifMatch: d.version });
    expect(stale.status).toBe(412);
  } else {
    const wrong = await mgr.post(`/approvals/${card!.step.id}/approve`, { revision_hash: "0".repeat(64), confirm_hold: true }, { ifMatch: d.version });
    expect(wrong.status).toBe(412);
  }
});

test("10a. same Idempotency-Key and body replays one action; different body is 422", async () => {
  const input = { title: uniq("Idempotent purchase"), category_id: cat(env, /^Other/).id, amount: { amount_minor: USD(100), currency: "USD" }, term_months: 1, no_quote_reason: "Small purchase." };
  const key = randomUUID();
  const [a, b] = await Promise.all([req.post("/requests", input, { key }), req.post("/requests", input, { key })]);
  const ok = [a, b].filter((r) => r.status === 201);
  expect(ok.length).toBeGreaterThanOrEqual(1);
  for (const r of [a, b]) expect([201, 409]).toContain(r.status);
  const c = await req.post("/requests", input, { key });
  expect(c.status).toBe(201);
  expect(c.body.id).toBe(ok[0].body.id);
  const d = await req.post("/requests", { ...input, title: input.title + " changed" }, { key });
  expect(d.status).toBe(422);
  const list = (await req.get("/requests", { scope: "mine", q: input.title })).body.items ?? [];
  expect(list.filter((x: Json) => x.title === input.title)).toHaveLength(1);
});

test("10b. a double approve with the same key decides once", async () => {
  const d = await req.raise({ title: uniq("Double tap equipment"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(1_000), currency: "USD" }, term_months: 1, no_quote_reason: "Price list." });
  const pending = d.steps.find((s: Json) => s.status === "pending");
  const mgr = await Api.as((await req.users()).find((u) => u.display_name === pending.approver.display_name)!.email.split("@")[0]);
  const card = await mgr.cardFor(d.id);
  const key = randomUUID();
  const body = { revision_hash: card!.request.revision.content_hash, confirm_hold: true };
  const [x, y] = await Promise.all([mgr.post(`/approvals/${card!.step.id}/approve`, body, { ifMatch: d.version, key }), mgr.post(`/approvals/${card!.step.id}/approve`, body, { ifMatch: d.version, key })]);
  expect([x.status, y.status].filter((s) => s === 200).length).toBeGreaterThanOrEqual(1);
  const after = await req.detail(d.id);
  const decisions = (after.timeline as Json[]).filter((e) => /step\.approved/.test(e.action) && e.entity_id === card!.step.id);
  expect(decisions).toHaveLength(1);
});
