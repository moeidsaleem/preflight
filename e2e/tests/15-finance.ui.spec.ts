import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { Api } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles, approveAll } from "../lib/world";
import { shot, watchConsole } from "../lib/ui";

// Point 15 (UI): Finance sees the pipeline and marks an approved request paid with an invoice reference.
test("Finance marks paid with invoice ref", async ({ page }, info) => {
  const errors = watchConsole(page);
  const a = await Api.as("lucas.mbeki"); const env = await loadEnv(a); rememberHandles(await a.users());
  const d = await a.raise({ title: uniq("Lubumbashi lab calibration"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(1_800), currency: "USD" }, term_months: 1, no_quote_reason: "Lab tariff." });
  await approveAll(a, d.id);
  await signIn(page, "tom.becker");
  await page.goto("/finance");
  await expect(page.getByTestId("finance-pipeline")).toBeVisible();
  await shot(page, "15-finance-pipeline", info);
  const row = page.getByTestId("finance-row").filter({ hasText: d.number });
  await row.click();
  await page.getByTestId("mark-paid").click();
  await page.getByTestId("invoice-ref").fill("INV-E2E-" + Date.now());
  await page.getByTestId("mark-paid-confirm").click();
  await expect.poll(async () => (await a.detail(d.id)).status, { timeout: 15_000 }).toBe("paid");
  await shot(page, "15-marked-paid", info);
  expect(errors).toEqual([]);
});
