import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { watchConsole, shot, isMobile } from "../lib/ui";
import { waitForMail } from "../lib/mailpit";
import { Api } from "../lib/api";

// Points 2 and 3 through the UI: Leila raises an IT request in CDF with a quote; the manager's email lands in Mailpit.
test("Leila raises an IT request with a quote through the wizard", async ({ page }, info) => {
  const errors = watchConsole(page);
  const since = new Date();
  await signIn(page, "leila.haddad");
  await page.getByTestId("nav-new").click();
  await expect(page.getByTestId("wizard")).toBeVisible();
  await shot(page, "02-wizard-start", info);

  await page.getByTestId("wizard-category").click();
  await page.getByRole("option", { name: /IT and Software/ }).click();
  await page.getByTestId("wizard-title").fill(`Fortinet renewal ${Date.now().toString(36)}`);
  await page.getByTestId("wizard-currency").click();
  await page.getByRole("option", { name: /CDF/ }).click();
  await page.getByTestId("wizard-quote-input").setInputFiles(new URL("../fixtures/quote-lubumbashi-bureautique.pdf", import.meta.url).pathname);

  const ai = await (await page.request.get("/version")).json();
  if (ai.ai_enabled) {
    await expect(page.getByTestId("ai-prefill")).toBeVisible({ timeout: 60_000 });
    await expect(page.getByTestId("wizard-amount")).not.toHaveValue("");
    await shot(page, "02-wizard-ai-prefill", info);
  } else {
    await page.getByTestId("wizard-amount").fill("20000000");
  }
  await expect(page.getByTestId("usd-at-locked-rate")).toContainText(/USD\s?[\d,]+/);
  await page.getByTestId("wizard-next").click();
  await expect(page.getByTestId("route-preview")).toBeVisible();
  await expect(page.getByTestId("route-preview")).toContainText(/IT/);
  await shot(page, "02-route-preview", info);
  await page.getByTestId("wizard-submit").click();
  await expect(page.getByTestId("approval-rail")).toBeVisible();
  await expect(page.getByTestId("request-status")).toHaveText(/in review|submitted/i);
  await shot(page, "02-submitted-rail", info);
  expect(errors).toEqual([]);

  // Point 3: the manager is emailed (Mailpit). The email carries a link, not an action.
  const me = await Api.as("leila.haddad");
  const waiting = (await me.get("/requests", { scope: "mine", limit: 1 })).body.items[0];
  const mgrName = waiting.rail?.next_approver?.display_name ?? (await me.detail(waiting.id)).steps.find((s: any) => s.status === "pending").approver.display_name;
  const mgr = (await me.users()).find((u) => u.display_name === mgrName)!;
  const mail = await waitForMail(mgr.email, /./, since);
  expect(mail.Subject).toMatch(/approv/i);
});
