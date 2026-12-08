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

test("9a. +5% needs Finance acknowledgement only; amount stays locked until then; diff is shown", async () => {
  const d = await approvedRequest("Customs broker retainer", 3_000);
  const r = await req.post(`/requests/${d.id}/revisions`, { amount: { amount_minor: USD(3_150), currency: "USD" }, term_months: 1, change_reason: "Added one shipment" }, { ifMatch: d.version });
  expect(r.status, JSON.stringify(r.body)).toBe(200);
  expect(r.body.status).toBe("revision_pending");
  expect(r.body.steps.filter((s: Json) => s.status === "pending"), "no approver is asked again for a small increase").toHaveLength(0);
  expect(JSON.stringify((await fin.get("/finance/queue")).body.pending_acknowledgements), "waits for Finance acknowledgement").toContain(d.id);
  expect(r.body.approved_revision_no, "amount stays locked at the approved revision").toBe(d.revision.rev_no);
  const diff = await req.get(`/requests/${d.id}/revisions/diff`, { from: d.revision.rev_no, to: r.body.revision.rev_no });
  expect(diff.status).toBe(200);
  expect(diff.body.classification).toBe("within_tolerance");
  expect(diff.body.changes.some((c: Json) => /amount/i.test(c.field))).toBe(true);
  const ack = await fin.post(`/finance/requests/${d.id}/acknowledge`, undefined, { ifMatch: r.body.version });
  expect(ack.status, JSON.stringify(ack.body)).toBe(200);
  expect(ack.body.status).toBe("approved");
  expect(ack.body.revision.amount.amount_minor).toBe(USD(3_150));
});

test("9b. +60% re-runs approval (revision_pending); a decrease is simply recorded", async () => {
  const d = await approvedRequest("Legal review of offtake terms", 4_000);
  const r = await req.post(`/requests/${d.id}/revisions`, { amount: { amount_minor: USD(6_400), currency: "USD" }, term_months: 1, change_reason: "Scope grew" }, { ifMatch: d.version });
  expect(r.status, JSON.stringify(r.body)).toBe(200);
  expect(r.body.status).toBe("revision_pending");
  expect(r.body.steps.some((s: Json) => s.status === "pending")).toBe(true);
  const done = await approveAll(req, d.id);
  expect(done.status).toBe("approved");
  expect(done.revisions.length).toBeGreaterThanOrEqual(2);

  const dec = await approvedRequest("Translation services", 2_000);
  const r2 = await req.post(`/requests/${dec.id}/revisions`, { amount: { amount_minor: USD(1_500), currency: "USD" }, term_months: 1, change_reason: "Smaller scope" }, { ifMatch: dec.version });
  expect(r2.status, JSON.stringify(r2.body)).toBe(200);
  expect(r2.body.status).toBe("approved");
  expect(r2.body.revisions.length).toBe(2);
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
