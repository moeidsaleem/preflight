import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";

// Nadia 4: one person, set dates. The never-delegated rules are a proposal awaiting confirmation.
let nadia: Api, omar: Api, env: Env;
const iso = (d: number) => new Date(Date.now() + d * 86_400_000).toISOString();

test.beforeAll(async () => {
  [nadia, omar] = await Promise.all(["nadia.frost", "omar.haddad"].map((h) => Api.as(h)));
  env = await loadEnv(nadia);
});

const endAll = async () => {
  for (const d of ((await nadia.get("/delegations")).body as Json[]).filter((d) => d.state === "active" || d.state === "scheduled")) await nadia.req("DELETE", `/delegations/${d.id}`);
};

test("11a. one person at a time: a second cover for the same dates is refused", async () => {
  await endAll();
  const first = await nadia.post("/delegations", { delegate_id: (await nadia.userByHandle("omar.haddad")).id, starts_at: iso(1), ends_at: iso(3), reason: "away" });
  expect(first.status, JSON.stringify(first.body)).toBe(201);
  const second = await nadia.post("/delegations", { delegate_id: (await nadia.userByHandle("daniel.reyes")).id, starts_at: iso(2), ends_at: iso(4), reason: "away" });
  expect(second.status).toBe(409);
  expect(second.body.type).toBe("one_delegate");
  await endAll();
});

test("11b. Omar covers for Nadia; approvals are marked on behalf of; the delegation can be ended", async () => {
  const omarU = await nadia.userByHandle("omar.haddad");
  await endAll();
  const dl = await nadia.post("/delegations", { delegate_id: omarU.id, starts_at: iso(-0.01), ends_at: iso(3), reason: "Travelling to Kolwezi" });
  expect(dl.status, JSON.stringify(dl.body)).toBe(201);
  expect(dl.body.state).toBe("active");

  const joseph = await Api.as("joseph.mwangi");
  const d = await joseph.raise({ title: uniq("Nairobi trading desk data feed"), category_id: cat(env, /^IT and Software/).id, amount: { amount_minor: USD(12_000), currency: "USD" }, term_months: 12, no_quote_reason: "Existing vendor renewal." });
  // Joseph's manager is Nadia, so one step of hers covers manager, IT and COO
  for (let i = 0; i < 4; i++) {
    const cur = await joseph.detail(d.id);
    const p = cur.steps.find((s: Json) => s.status === "pending");
    if (!p) break;
    const card = await omar.cardFor(d.id);
    expect(card, "Omar sees Nadia's step while covering").toBeTruthy();
    expect(card!.on_behalf_of?.display_name).toBe("Nadia Frost");
    const r = await omar.approve(d.id, { on_behalf_of: card!.on_behalf_of.id });
    expect(r.status, JSON.stringify(r.body)).toBe(200);
  }
  const done = await joseph.detail(d.id);
  expect(done.status).toBe("approved");
  const behalf = (done.timeline as Json[]).filter((e) => e.on_behalf_of?.display_name === "Nadia Frost");
  expect(behalf.length, "audit shows on behalf of").toBeGreaterThan(0);
  expect(done.steps.some((s: Json) => s.on_behalf_of?.display_name === "Nadia Frost")).toBe(true);

  const ended = await nadia.req("DELETE", `/delegations/${dl.body.id}`);
  expect(ended.status).toBe(204);
  const mine = (await nadia.get("/delegations")).body as Json[];
  expect(mine.find((x) => x.id === dl.body.id)?.state).toBe("revoked");
  expect((await omar.get("/me")).body.delegations_in ?? []).toHaveLength(0);
});

test("Nadia 4: above the cap waits for her or goes to the Head of Finance", async () => {
  await endAll();
  expect((await nadia.post("/delegations", { delegate_id: (await nadia.userByHandle("omar.haddad")).id, starts_at: iso(-0.01), ends_at: iso(2), reason: "away" })).status).toBe(201);
  const joseph = await Api.as("joseph.mwangi");
  const d = await joseph.raise({ title: uniq("Port concession advisory"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(40_000), currency: "USD" }, term_months: 1, no_quote_reason: "Engagement letter to follow." });
  expect(await omar.cardFor(d.id), "what he may not decide is not shown to him").toBeUndefined();
  expect((await omar.get(`/requests/${d.id}`)).status, "nor readable").toBe(404);
  const seen = await joseph.detail(d.id);
  const step = seen.steps.find((s: Json) => s.status === "pending");
  const refused = await omar.post(`/approvals/${step.id}/approve`, { confirm_hold: true }, { ifMatch: seen.version });
  expect(refused.status).toBe(403);
  expect(refused.body.type).toBe("delegate_over_cap");
  const tom = await Api.as("tom.becker");
  expect((await tom.approve(d.id)).status).toBe(200);
  expect((await joseph.detail(d.id)).status).toBe("approved");
  await endAll();
});

test("11c. a delegation window in the past is ended", async () => {
  const omarU = await nadia.userByHandle("omar.haddad");
  const r = await nadia.post("/delegations", { delegate_id: omarU.id, starts_at: iso(-3), ends_at: iso(-1), reason: "past" });
  if (r.status === 201) expect(r.body.state).toBe("ended");
  else expect(r.status).toBe(422);
});
