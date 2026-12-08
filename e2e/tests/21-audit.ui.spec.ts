import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { shot } from "../lib/ui";

// Point 21 (UI): the auditor verifies the chain and downloads the CSV.
test("auditor verifies the hash chain and exports CSV", async ({ page }, info) => {
  await signIn(page, "elena.petrova");
  await page.goto("/audit");
  await expect(page.getByTestId("audit-row").first()).toBeVisible();
  await page.getByTestId("audit-verify").click();
  await expect(page.getByTestId("chain-status")).toHaveText(/verified|intact|ok/i);
  await shot(page, "21-chain-verified", info);
  const [dl] = await Promise.all([page.waitForEvent("download"), page.getByTestId("audit-export").click()]);
  expect(dl.suggestedFilename()).toMatch(/\.csv$/);
});
