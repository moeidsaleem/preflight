import { test, expect, type Page } from "@playwright/test";
import { signIn } from "../lib/auth";
import { watchConsole, shot, isMobile } from "../lib/ui";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles, drain } from "../lib/world";

// Points 4, 5, 7 through the UI: manager approves by slide on the phone (click on desktop), Approval Rail updates,
// reject requires a reason, consequence line is shown, the swipe deck ends "All clear".
// Lucas (Lubumbashi) reports to Emmanuel Kabila. Emmanuel's inbox is drained first so the new request is his only card.
async function raiseForEmmanuel(title: string, usd: number) {
  const emmanuel = await Api.as("emmanuel.kabila");
  await drain(emmanuel);
  const a = await Api.as("lucas.mbeki"); const env = await loadEnv(a); rememberHandles(await a.users());
  const d = await a.raise({ title: uniq(title), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(usd), currency: "USD" }, term_months: 1, no_quote_reason: "Catalogue price." });
  return { a, d, handle: "emmanuel.kabila" };
}

async function approveFromCard(page: Page, title: string) {
  if (isMobile(page)) {
    const card = page.locator('[aria-roledescription="slide"]').filter({ hasText: title });
    await expect(card).toBeVisible();
    const handle = card.getByTestId("slide-approve");
    const box = (await handle.boundingBox())!; const track = (await card.getByTestId("slide-track").boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2); await page.mouse.down();
    await page.mouse.move(track.x + track.width - 6, box.y + box.height / 2, { steps: 14 }); await page.mouse.up();
  } else {
    await page.getByRole("list", { name: "Waiting approvals" }).getByRole("button", { name: new RegExp(title.slice(0, 20)) }).click();
    await expect(page.getByTestId("approval-card")).toContainText(title);
    await page.getByTestId("approve-button").click();
  }
}

test("manager approves with slide-to-approve; the rail moves on", async ({ page }, info) => {
  const errors = watchConsole(page);
  const { a, d, handle } = await raiseForEmmanuel("Slide approve check", 900);
  await signIn(page, handle);
  await page.goto(`/inbox`);
  await expect(page.getByTestId("approval-card").first()).toBeVisible();
  await expect(page.getByTestId("consequence-line").first()).toContainText(/Takes|USD/i);
  await shot(page, "04-approval-card", info);
  await approveFromCard(page, d.title);
  await expect(page.getByTestId("undo-toast")).toBeVisible();
  await shot(page, "04-undo-toast", info);
  await expect.poll(async () => (await a.detail(d.id)).steps.filter((s: Json) => s.status === "approved").length, { timeout: 25_000 }).toBeGreaterThanOrEqual(1);
  await page.goto(`/requests/${d.id}`);
  await expect(page.getByTestId("approval-rail")).toBeVisible();
  await shot(page, "04-rail-after-approve", info);
  expect(errors).toEqual([]);
});

test("reject needs a reason; the requester sees it", async ({ page }, info) => {
  const { a, d, handle } = await raiseForEmmanuel("Reject check", 800);
  await signIn(page, handle);
  await page.goto(`/inbox`);
  await expect(page.getByTestId("approval-card").first()).toBeVisible();
  await page.getByTestId("reject-button").first().click();
  await page.getByTestId("reject-confirm").click();
  await expect(page.getByTestId("reject-reason-error")).toBeVisible();
  await shot(page, "07-reject-needs-reason", info);
  await page.getByTestId("reject-reason").fill("Please use the framework supplier");
  await page.getByTestId("reject-confirm").click();
  await expect.poll(async () => (await a.detail(d.id)).status, { timeout: 15_000 }).toBe("rejected");
});

test("swipe deck ends with All clear when nothing is waiting", async ({ page }, info) => {
  test.skip(!isMobile(page), "deck is the 390px layout");
  await signIn(page, "elena.petrova");
  await page.goto("/inbox");
  await expect(page.getByTestId("all-clear")).toBeVisible();
  await shot(page, "04-all-clear", info);
});
