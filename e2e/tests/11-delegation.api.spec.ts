import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";

// Point 11: Nadia names a deputy for dates; a deputy outside the allowed list is refused;
// the audit says "on behalf of"; the delegation ends on its end date.
let nadia: Api, omar: Api, hassan: Api, daniel: Api, env: Env;
const iso = (d: number) => new Date(Date.now() + d * 86_400_000).toISOString();

test.beforeAll(async () => {
  [nadia, omar, hassan, daniel] = await Promise.all(["nadia.frost", "omar.haddad", "hassan.idris", "daniel.reyes"].map((h) => Api.as(h)));
  env = await loadEnv(nadia);
});

test("11a. a deputy outside the allowed list is refused", async () => {
  const daniel_ = await nadia.userByHandle("daniel.reyes");
  const r = await nadia.post("/delegations", { delegate_id: daniel_.id, starts_at: iso(0), ends_at: iso(2), reason: "away" });
  expect(r.status).toBe(422);
  expect(JSON.stringify(r.body)).toMatch(/allowed|delegate/i);
});

test("11b. Omar covers for Nadia; approvals are marked on behalf of; the delegation can be ended", async () => {
  const omarU = await nadia.userByHandle("omar.haddad");
  const existing = ((await nadia.get("/delegations")).body as Json[]).filter((d) => d.state === "active" || d.state === "scheduled");
  for (const d of existing) await nadia.req("DELETE", `/delegations/${d.id}`);
  const dl = await nadia.post("/delegations", { delegate_id: omarU.id, starts_at: iso(-0.01), ends_at: iso(3), reason: "Travelling to Kolwezi" });
  expect(dl.status, JSON.stringify(dl.body)).toBe(201);
  expect(dl.body.state).toBe("active");

  const joseph = await Api.as("joseph.mwangi");
  const d = await joseph.raise({ title: uniq("Nairobi trading desk data feed"), category_id: cat(env, /^IT and Software/).id, amount: { amount_minor: USD(12_000), currency: "USD" }, term_months: 12, no_quote_reason: "Existing vendor renewal." });
  // walk manager (Joseph's manager is Nadia) / IT (Daniel) / COO (Nadia) until Omar has the Nadia step
  for (let i = 0; i < 4; i++) {
    const cur = await joseph.detail(d.id);
    const p = cur.steps.find((s: Json) => s.status === "pending");
    if (!p) break;
    if (p.approver.display_name === "Daniel Reyes") { expect((await daniel.approve(d.id)).status).toBe(200); continue; }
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

test("11c. a delegation window in the past is ended", async () => {
  const omarU = await nadia.userByHandle("omar.haddad");
  const r = await nadia.post("/delegations", { delegate_id: omarU.id, starts_at: iso(-3), ends_at: iso(-1), reason: "past" });
  if (r.status === 201) expect(r.body.state).toBe("ended");
  else expect(r.status).toBe(422);
});
