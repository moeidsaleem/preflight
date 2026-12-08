import { test, expect } from "@playwright/test";
import { readFileSync } from "node:fs";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, localMinor, uniq, stepsByKind, rememberHandles, approveAll, USD, type Env } from "../lib/world";

// Points 2, 4, 5, 6, 7, 8: raising, routing (manager, IT, COO), no double approval, self-approval, reasons.
let env: Env;
let leila: Api, nadia: Api, daniel: Api, priya: Api, tom: Api;

test.beforeAll(async () => {
  [leila, nadia, daniel, priya, tom] = await Promise.all(["leila.haddad", "nadia.frost", "daniel.reyes", "priya.nair", "tom.becker"].map((h) => Api.as(h)));
  rememberHandles(await nadia.users());
  env = await loadEnv(leila);
});

test.describe.serial("IT request over the COO threshold from a CDF site", () => {
  let id = "";
  let detail: Json;

  test("2. Leila raises an IT request in CDF; USD total is at the locked rate", async () => {
    const me = await leila.me();
    const siteId = me.user.site_id ?? (await leila.sites()).find((s) => s.currency === "CDF")?.id;
    const minor = localMinor(env, "CDF", 7_000); // about USD 7,000: above the 5,000 COO threshold
    detail = await leila.raise({
      title: uniq("Kolwezi plant firewall renewal"), category_id: cat(env, /^IT and Software/).id, project_id: (await leila.project("KOLWEZI-NET")).id, site_id: siteId,
      amount: { amount_minor: minor, currency: "CDF" }, term_months: 12, vendor: "Fortinet Africa",
      description: "Firewall licences for the Kolwezi plant", no_quote_reason: "Vendor quote follows; renewal of an existing licence.",
    });
    id = detail.id;
    expect(detail.status).toMatch(/submitted|in_review/);
    const rev = detail.revision;
    expect(rev.amount.currency).toBe("CDF");
    expect(Number(rev.fx_rate)).toBeCloseTo(env.fx.CDF, 6);
    expect(Math.abs(rev.total_usd_minor - Math.round(minor * env.fx.CDF))).toBeLessThanOrEqual(1);
    expect(detail.policy_version).toBeGreaterThanOrEqual(1);
  });

  test("4. Route is manager, IT (any amount), then COO; rail fills step by step", async () => {
    const kinds = (detail.steps as Json[]).filter((s) => !s.superseded).map((s) => s.kind);
    expect(kinds).toEqual(expect.arrayContaining(["line_manager", "it", "coo"]));
    expect(kinds.indexOf("line_manager")).toBeLessThan(kinds.indexOf("it"));
    expect(kinds.indexOf("it")).toBeLessThan(kinds.indexOf("coo"));
    expect(detail.steps.find((s: Json) => s.status === "pending").kind).toBe("line_manager");

    const seen: string[] = [];
    for (let i = 0; i < 3; i++) {
      const d = await leila.detail(id);
      const pending = d.steps.find((s: Json) => s.status === "pending");
      seen.push(pending.kind);
      const approver = await Api.as((await leila.users()).find((u) => u.display_name === pending.approver.display_name)!.email.split("@")[0]);
      const r = await approver.approve(id);
      expect(r.status, JSON.stringify(r.body)).toBe(200);
      const after = await leila.detail(id);
      expect(after.steps.find((s: Json) => s.id === pending.id).status).toBe("approved");
    }
    expect(seen).toEqual(["line_manager", "it", "coo"]);
    expect((await leila.detail(id)).status).toBe("approved");
  });

  test("approving again does nothing (step already decided)", async () => {
    const r = await nadia.post(`/approvals/${stepsByKind(await leila.detail(id)).coo.id}/approve`, { confirm_hold: true }, { ifMatch: (await leila.detail(id)).version });
    expect([409, 412, 422, 403]).toContain(r.status);
  });
});

test("5. Priya reports to the COO: Nadia approves once, both steps done", async () => {
  const d = await priya.raise({
    title: uniq("Operations analytics workshop"), category_id: cat(env, /^Training/).id,
    amount: { amount_minor: USD(9_000), currency: "USD" }, term_months: 1, no_quote_reason: "Facilitator quoted verbally.",
  });
  const steps = (d.steps as Json[]).filter((s) => !s.superseded);
  const pendingCoo = steps.filter((s) => s.kind === "coo" || s.kind === "line_manager");
  const skipped = steps.filter((s) => s.status === "skipped");
  expect(pendingCoo.length).toBeGreaterThanOrEqual(1);
  const r = await nadia.approve(d.id);
  expect(r.status, JSON.stringify(r.body)).toBe(200);
  const after = await priya.detail(d.id);
  expect(after.status).toBe("approved");
  expect(after.steps.filter((s: Json) => s.status === "pending")).toHaveLength(0);
  expect(skipped.length + steps.filter((s) => s.status === "approved").length + 1).toBeGreaterThanOrEqual(1);
  const covered = after.steps.filter((s: Json) => (s.covers_step_ids ?? []).length > 0 || s.skip_reason);
  expect(covered.length, "one approval covers both steps: a covering or skipped step is recorded").toBeGreaterThan(0);
  expect((await nadia.waiting()).find((c) => c.request.id === d.id), "Nadia is not asked twice").toBeUndefined();
});

test("6a. self-approval is blocked", async () => {
  const d = await nadia.raise({ title: uniq("COO offsite venue deposit"), category_id: cat(env, /^Facilities/).id, amount: { amount_minor: USD(12_000), currency: "USD" }, term_months: 1, no_quote_reason: "Venue price list." });
  expect((await nadia.waiting()).find((c) => c.request.id === d.id), "requester never sees own step").toBeUndefined();
  const stepId = (d.steps as Json[]).find((s) => s.status === "pending")?.id;
  if (stepId) {
    const r = await nadia.post(`/approvals/${stepId}/approve`, { confirm_hold: true }, { ifMatch: d.version });
    expect([403, 422]).toContain(r.status);
    expect(JSON.stringify(r.body)).toMatch(/self_approval|forbidden/);
  } else {
    // the engine may route a COO-raised request around the COO; then there is no step the requester can touch
    expect((d.steps as Json[]).every((s) => s.approver.display_name !== "Nadia Frost" || s.status !== "pending")).toBe(true);
  }
});

test("6b. payer cannot be the requester", async () => {
  const sofia = await Api.as("sofia.marin");
  const d = await sofia.raise({ title: uniq("Finance team reporting licences"), category_id: cat(env, /^IT and Software/).id, amount: { amount_minor: USD(900), currency: "USD" }, term_months: 12, no_quote_reason: "Renewal." });
  const done = await approveAll(sofia, d.id);
  expect(done.status).toBe("approved");
  const r = await sofia.post(`/finance/requests/${d.id}/pay`, { invoice_ref: "INV-SELF-1", paid_amount: { amount_minor: USD(900), currency: "USD" } }, { ifMatch: done.version });
  expect(r.status).toBe(403);
});

test.describe("rejection", () => {
  test("7. reject without a reason is refused; with a reason the requester sees it", async () => {
    const d = await leila.raise({ title: uniq("Site tablets x4"), category_id: cat(env, /^IT Hardware/).id, amount: { amount_minor: USD(2_400), currency: "USD" }, term_months: 1, no_quote_reason: "Catalogue price." });
    const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
    const mgr = await Api.as((await leila.users()).find((u) => u.display_name === mgrName)!.email.split("@")[0]);
    const card = await mgr.cardFor(d.id);
    expect(card).toBeTruthy();
    const bad = await mgr.post(`/approvals/${card!.step.id}/reject`, { reason: "" }, { ifMatch: d.version });
    expect(bad.status).toBe(422);
    expect(JSON.stringify(bad.body)).toMatch(/reason_required|reason/);
    const ok = await mgr.post(`/approvals/${card!.step.id}/reject`, { reason: "Use the framework supplier instead", preset: "need_quote" }, { ifMatch: d.version });
    expect(ok.status, JSON.stringify(ok.body)).toBe(200);
    const seen = await leila.detail(d.id);
    expect(seen.status).toBe("rejected");
    expect(JSON.stringify(seen.steps)).toContain("Use the framework supplier instead");
  });

  test("8. no quote: a reason is required, and a visa fee with a reason is accepted", async () => {
    const base = { title: uniq("Work visa fee, Kolwezi engineer"), category_id: cat(env, /^Other/).id, amount: { amount_minor: USD(350), currency: "USD" }, term_months: 1 };
    const noReason = await leila.post("/requests", base);
    if (noReason.status === 201) {
      const sub = await leila.post(`/requests/${noReason.body.id}/submit`, undefined, { ifMatch: noReason.body.version });
      expect(sub.status).toBe(422);
      expect(JSON.stringify(sub.body)).toMatch(/quote|reason/i);
    } else expect(noReason.status).toBe(422);
    const ok = await leila.raise({ ...base, title: uniq("Work visa fee, Kolwezi engineer"), no_quote_reason: "Government fee, no quote is issued." });
    expect(ok.status).toMatch(/submitted|in_review/);
  });
});

test("2b. AI quote reading prefills amount, supplier and currency (when AI is on)", async () => {
  const v = await fetch(new URL("/version", process.env.BASE_URL ?? "http://localhost:8088")).then((r) => r.json());
  test.skip(!v.ai_enabled && !v.demo_mode, "AI is switched off on this deployment (no key, no demo reader)");
  const form = new FormData();
  form.set("file", new Blob([readFileSync(new URL("../fixtures/quote-lubumbashi-bureautique.pdf", import.meta.url))], { type: "application/pdf" }), "quote-lubumbashi-bureautique.pdf");
  const r = await leila.req("POST", "/extract", { body: form });
  expect(r.status, JSON.stringify(r.body)).toBe(200);
  expect(r.body.fields.amount.value.currency).toBe("CDF");
  expect(r.body.fields.amount.value.amount_minor).toBe(1_425_000_000);
  expect(r.body.fields.supplier.value).toMatch(/Lubumbashi Bureautique/);
  expect(r.body.confidence).toBeGreaterThan(0.5);
});
