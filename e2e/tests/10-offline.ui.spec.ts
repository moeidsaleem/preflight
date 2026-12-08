import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles, drain } from "../lib/world";
import { shot, isMobile } from "../lib/ui";

// Point 10 (UI half): an approval made offline is queued and replays exactly once when the network returns.
test("offline approval replays once", async ({ page, context }, info) => {
  await drain(await Api.as("emmanuel.kabila"));
  const a = await Api.as("lucas.mbeki"); const env = await loadEnv(a); rememberHandles(await a.users());
  const d = await a.raise({ title: uniq("Offline approve check"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(650), currency: "USD" }, term_months: 1, no_quote_reason: "Parts." });
  const handle = "emmanuel.kabila";
  await signIn(page, handle);
  await page.goto("/inbox");
  await expect(page.getByTestId("approval-card").first()).toBeVisible();
  await page.waitForTimeout(1500); // service worker settles
  await context.setOffline(true);
  await expect(page.getByTestId("offline-banner")).toBeVisible();
  if (isMobile(page)) {
    const h = (await page.getByTestId("slide-approve").first().boundingBox())!;
    const t = (await page.getByTestId("slide-track").first().boundingBox())!;
    await page.mouse.move(h.x + h.width / 2, h.y + h.height / 2); await page.mouse.down();
    await page.mouse.move(t.x + t.width - 6, h.y + h.height / 2, { steps: 14 }); await page.mouse.up();
  } else await page.getByTestId("approve-button").click();
  await expect(page.getByTestId("queued-count")).toHaveText(/1/);
  await shot(page, "10-offline-queued", info);
  expect((await a.detail(d.id)).steps.filter((s: Json) => s.status === "approved")).toHaveLength(0);
  await context.setOffline(false);
  await expect.poll(async () => (await a.detail(d.id)).steps.filter((s: Json) => s.status === "approved").length, { timeout: 30_000 }).toBe(1);
  await expect(page.getByTestId("queued-count")).toHaveCount(0);
  const approvals = ((await a.detail(d.id)).timeline as Json[]).filter((e) => /step\.approved/.test(e.action));
  expect(approvals).toHaveLength(1);
});
