import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { watchConsole, shot } from "../lib/ui";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, approveAll, rememberHandles, USD } from "../lib/world";

// Nadia's answers, as they show on screen.
test("Nadia 2, 5, 7: a subscription shows its annual total, no sensitive switch, the rate names its month", async ({ page }, info) => {
  const errors = watchConsole(page);
  await signIn(page, "lucas.mbeki");
  await page.getByTestId("nav-new").first().click();
  await page.locator('[data-testid="wizard-category"][data-code="PRO"]').click();
  await page.getByTestId("wizard-next").click();
  await page.getByTestId("wizard-next").click();
  await page.getByTestId("wizard-no-quote-reason").fill("List price on the supplier site");
  await page.getByTestId("wizard-next").click();
  await page.getByTestId("wizard-title").fill(uniq("Survey data subscription"));
  await page.getByTestId("wizard-currency").click();
  await page.getByRole("option", { name: "CDF" }).click();
  await page.getByTestId("wizard-amount").fill("2000000");
  await page.getByRole("switch", { name: "Amount is per month" }).click();
  await page.getByRole("switch", { name: "Recurring" }).click();
  await expect(page.locator("#w-term")).toHaveValue("12");
  await expect(page.getByTestId("usd-at-locked-rate")).toHaveAttribute("data-usd-minor", String(USD(8_400)));
  await expect(page.getByTestId("fx-month")).toContainText(/month-end rate/);
  await shot(page, "25-subscription-annual", info);
  await page.getByTestId("wizard-next").click();
  await expect(page.getByTestId("route-preview")).toBeVisible();
  await expect(page.getByText(/sensitive/i)).toHaveCount(0);
  await page.getByTestId("wizard-submit").click();
  await expect(page.getByTestId("fx-rates")).toContainText(/month-end rate/);
  expect(errors).toEqual([]);
});

test("Nadia 3: an approved request offers a lower amount here, or a new linked request", async ({ page }, info) => {
  const errors = watchConsole(page);
  const lucas = await Api.as("lucas.mbeki");
  rememberHandles(await lucas.users());
  const env = await loadEnv(lucas);
  const d = await lucas.raise({ title: uniq("Lab calibration"), category_id: cat(env, /^Professional Services/).id, amount: { amount_minor: USD(1_000), currency: "USD" }, term_months: 1, no_quote_reason: "Fixed tariff." });
  expect((await approveAll(lucas, d.id)).status).toBe("approved");
  await signIn(page, "lucas.mbeki");
  await page.goto(`/requests/${d.id}`);
  await page.getByRole("button", { name: "Record a lower amount" }).click();
  await page.locator("#rv-amt").fill("1100");
  await expect(page.getByTestId("revise-outcome")).toContainText("new request");
  await expect(page.getByRole("button", { name: "Record", exact: true })).toBeDisabled();
  await shot(page, "25-higher-refused", info);
  await page.keyboard.press("Escape");
  await page.getByTestId("follow-up").click();
  await expect(page.getByTestId("replacement-link")).toContainText(d.number);
  await shot(page, "25-linked-request", info);
  await page.getByTestId("edit-draft").click();
  await page.locator("#ed-amt").fill("1100");
  await page.getByTestId("edit-no-quote").fill("Supplier confirmed the new tariff by phone");
  await page.getByRole("button", { name: "Save and submit" }).click();
  await expect(page.getByTestId("request-status")).toHaveText(/in review|submitted/i);
  expect(errors).toEqual([]);
});

test("Nadia 4: one person for the dates, with what is never delegated; Finance publishes month-end rates", async ({ page }, info) => {
  const errors = watchConsole(page);
  await signIn(page, "nadia.frost");
  await page.goto("/delegation");
  await expect(page.getByTestId("never-delegated")).toContainText("25,000");
  await expect(page.getByText(/allowed list/i)).toHaveCount(0);
  await shot(page, "25-delegation", info);
  await page.context().clearCookies();
  await signIn(page, "tom.becker");
  await page.goto("/finance");
  await page.getByTestId("fx-rates-panel").scrollIntoViewIfNeeded();
  await expect(page.getByTestId("fx-rates-panel")).toContainText("CDF");
  await shot(page, "25-month-end-rates", info);
  const blocked = (await (await Api.as("tom.becker")).get("/fx-rates")).body as Json[];
  expect(blocked.every((r) => /^\d{4}-\d{2}$/.test(r.month))).toBe(true);
  expect(errors).toEqual([]);
});
