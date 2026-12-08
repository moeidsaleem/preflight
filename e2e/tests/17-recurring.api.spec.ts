import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, approveAll, rememberHandles, type Env } from "../lib/world";

// Point 17: recurring spend: approve the full term once; a renewal reminder creates a new request.
let env: Env; let hassan: Api, admin: Api;
test.beforeAll(async () => { [hassan, admin] = await Promise.all([Api.as("hassan.idris"), Api.as("karim.saleh")]); rememberHandles(await hassan.users()); env = await loadEnv(hassan); });

test("recurring request carries its renewal date; the renewal job drafts a new request", async () => {
  const renewal = new Date(Date.now() + 20 * 86_400_000).toISOString().slice(0, 10);
  const d = await hassan.raise({ title: uniq("Market data licence"), vendor: "Atlas Data Ltd", category_id: cat(env, /^IT and Software/).id, amount: { amount_minor: USD(900), currency: "USD" }, amount_is_per_month: true, term_months: 12, recurring: true, renewal_date: renewal, no_quote_reason: "Existing licence." });
  expect(d.recurring).toBe(true);
  expect(d.revision.total_usd_minor, "full term value is what is approved").toBe(USD(10_800));
  await approveAll(hassan, d.id);
  const run = await admin.post("/admin/jobs/renewals/run", { within_days: 30 });
  test.skip(![200, 202].includes(run.status), "renewal job trigger not exposed on this build (POST /admin/jobs/renewals/run)");
  const end = Date.now() + 60_000;
  let found: Json | undefined;
  while (Date.now() < end && !found) {
    const mine = (await hassan.get("/requests", { scope: "mine", status: "draft", limit: 100 })).body.items as Json[];
    found = mine.find((r) => /renewal/i.test(r.title) && r.title.includes("Market data licence".slice(0, 10)));
    if (!found) await new Promise((r) => setTimeout(r, 2000));
  }
  expect(found, "a renewal request was created for the requester").toBeTruthy();
});
