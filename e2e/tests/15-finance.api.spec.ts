import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles, approveAll, type Env } from "../lib/world";
import { readFileSync } from "node:fs";

// Point 15: approved, invoiced, paid and unpaid; mark paid with invoice ref; AI invoice match.
let env: Env; let req: Api, tom: Api;
test.beforeAll(async () => { [req, tom] = await Promise.all([Api.as("grace.kimaro"), Api.as("tom.becker")]); rememberHandles(await req.users()); env = await loadEnv(req); });

test("Finance queue shows the pipeline; mark paid with an invoice reference", async () => {
  const d = await req.raise({ title: uniq("Dar es Salaam port agent fees"), vendor: "Coastline Port Agency", category_id: cat(env, /^Logistics/).id, amount: { amount_minor: USD(2_600), currency: "USD" }, term_months: 1, no_quote_reason: "Agent tariff." });
  const done = await approveAll(req, d.id);
  expect(done.status).toBe("approved");
  const q = (await tom.get("/finance/queue")).body;
  expect(JSON.stringify(q)).toContain(d.id);
  const unpaid = (await tom.get("/finance/queue", { stage: "unpaid" })).body;
  expect(JSON.stringify(unpaid)).toContain(d.id);
  const noRef = await tom.post(`/finance/requests/${d.id}/pay`, { invoice_ref: "", paid_amount: { amount_minor: USD(2_600), currency: "USD" } }, { ifMatch: done.version });
  expect(noRef.status).toBe(422);
  const paid = await tom.post(`/finance/requests/${d.id}/pay`, { invoice_ref: "INV-" + Date.now(), paid_amount: { amount_minor: USD(2_600), currency: "USD" }, paid_at: new Date().toISOString() }, { ifMatch: done.version });
  expect(paid.status, JSON.stringify(paid.body)).toBe(200);
  expect(paid.body.status).toBe("paid");
  expect(paid.body.payments?.[0]?.invoice_ref).toMatch(/^INV-/);
  expect(JSON.stringify((await tom.get("/finance/queue", { stage: "paid" })).body)).toContain(d.id);
  const staffPay = await req.post(`/finance/requests/${d.id}/pay`, { invoice_ref: "X", paid_amount: { amount_minor: USD(2_600), currency: "USD" } }, { ifMatch: paid.body.version });
  expect(staffPay.status).toBe(403);
});

test("AI invoice match suggests the approved request; Finance confirms", async () => {
  // The Meridian Assay invoice (AED 22,680, ref PO-LUB-0147) is the AI fixture; raise and approve the request it belongs to.
  const d = await req.raise({ title: uniq("Assay laboratory certification, Lubumbashi"), vendor: "Meridian Assay FZE", description: "PO-LUB-0147", category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: 2_268_000, currency: "AED" }, term_months: 1, no_quote_reason: "Laboratory tariff." });
  await approveAll(req, d.id);
  const form = new FormData();
  form.set("file", new Blob([readFileSync(new URL("../fixtures/invoice-meridian-assay.pdf", import.meta.url))], { type: "application/pdf" }), "invoice-meridian-assay.pdf");
  const up = await tom.req("POST", "/finance/invoices", { body: form });
  test.skip(up.status === 503 || up.status === 501, "AI is off on this deployment");
  expect(up.status, JSON.stringify(up.body)).toBe(201);
  expect(up.body.matches.length, "at least one suggested match").toBeGreaterThan(0);
  const best = up.body.matches.find((m: Json) => m.request_id === d.id) ?? up.body.matches[0];
  expect(best.request_id, "the request we just approved is the best match").toBe(d.id);
  expect(best.status).toBe("suggested");
  expect(best.score).toBeGreaterThan(0.5);
  const ok = await tom.post(`/finance/invoices/${up.body.attachment.id}/matches/${best.request_id}`, { decision: "confirm" });
  expect(ok.status, JSON.stringify(ok.body)).toBe(200);
});
