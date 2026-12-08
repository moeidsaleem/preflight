import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";
import { waitForMail, firstLink, body } from "../lib/mailpit";
import { BASE_URL } from "../lib/env";

// Point 3: manager gets email (Mailpit) and Teams payload; link opens a confirm screen (no action on GET);
// reminder then escalation after the SLA.
let env: Env; let grace: Api, admin: Api;
test.beforeAll(async () => { [grace, admin] = await Promise.all([Api.as("grace.kimaro"), Api.as("karim.saleh")]); env = await loadEnv(grace); });

test("manager is emailed; the link never acts on GET; a Teams payload is recorded", async () => {
  const since = new Date();
  const d = await grace.raise({ title: uniq("Mailpit approval check"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(1_200), currency: "USD" }, term_months: 1, no_quote_reason: "Parts." });
  const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
  const mgr = (await grace.users()).find((u) => u.display_name === mgrName)!;
  const mail = await waitForMail(mgr.email, /approval|approve|Mailpit approval check/i, since);
  const m = await body(mail.ID);
  expect(m.Text + m.HTML).toContain(d.number);
  const link = await firstLink(mail.ID, new RegExp(BASE_URL.replace(/[.]/g, "\\.")));
  const res = await fetch(link, { redirect: "manual" });
  expect([200, 302, 303, 307]).toContain(res.status);
  expect((await grace.detail(d.id)).status, "GET on the email link changed nothing").toMatch(/submitted|in_review/);
  const mgrApi = await Api.as(mgr.email.split("@")[0]);
  const token = new URL(link).pathname.split("/").pop()!;
  const card = await mgrApi.get(`/action-links/${token}`);
  expect([200, 410]).toContain(card.status);
  expect((await grace.detail(d.id)).status).toMatch(/submitted|in_review/);

  const cards = ((await admin.get("/admin/notifications", { channel: "teams" })).body as Json[]).filter((n) => n.request_id === d.id);
  expect(cards.length, "a Teams card is stored for the approver").toBeGreaterThan(0);
  expect(JSON.stringify(cards[0].payload)).toMatch(/AdaptiveCard/);
  expect(((await mgrApi.get("/notifications")).body as Json[]).some((n) => n.request_id === d.id), "in-app notification too").toBe(true);
});

test("reminder and escalation fire after the SLA (policy with a zero-hour SLA, demo clock)", async () => {
  test.slow();
  const current = ((await admin.get("/admin/policies")).body as Json[]).find((p) => p.active)!;
  const v = await admin.post("/admin/policies", { config: { ...current.config, reminder_hours: 0, escalation_hours: 0 }, note: "e2e: zero-hour SLA for reminder/escalation" });
  test.skip(v.status !== 201, "zero-hour SLA not accepted: reminders cannot be exercised without waiting 24h");
  try {
    const since = new Date();
    const d = await grace.raise({ title: uniq("SLA reminder check"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(700), currency: "USD" }, term_months: 1, no_quote_reason: "Parts." });
    const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
    const mgr = (await grace.users()).find((u) => u.display_name === mgrName)!;
    await waitForMail(mgr.email, /reminder/i, since, 150_000);
    const end = Date.now() + 150_000;
    let escalated = false;
    while (Date.now() < end && !escalated) {
      escalated = JSON.stringify((await grace.detail(d.id)).timeline).match(/escalat/i) !== null;
      if (!escalated) await new Promise((r) => setTimeout(r, 3000));
    }
    expect(escalated, "escalation recorded in the timeline").toBe(true);
  } finally {
    await admin.post("/admin/policies", { config: current.config, note: "e2e: restore SLA" });
  }
});
