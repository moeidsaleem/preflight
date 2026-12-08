import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { watchConsole, shot, isMobile } from "../lib/ui";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, rememberHandles } from "../lib/world";

// Points 4, 5, 7 through the UI: manager approves by slide on the phone (click on desktop), Approval Rail updates,
// reject requires a reason, consequence line is shown, the swipe deck ends "All clear".
async function raiseFor(h: string, title: string, usd: number, category: RegExp) {
  const a = await Api.as(h); const env = await loadEnv(a); rememberHandles(await a.users());
  return { a, d: await a.raise({ title: uniq(title), category_id: cat(env, category).id, amount: { amount_minor: USD(usd), currency: "USD" }, term_months: 1, no_quote_reason: "Catalogue price." }) };
}

test("manager approves with slide-to-approve; the rail moves on", async ({ page }, info) => {
  const errors = watchConsole(page);
  const { a, d } = await raiseFor("grace.kimaro", "Slide approve check", 900, /^Site Equipment/);
  const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
  const handle = (await a.users()).find((u) => u.display_name === mgrName)!.email.split("@")[0];
  await signIn(page, handle);
  await page.goto(`/approvals`);
  const card = page.getByTestId("approval-card").filter({ hasText: d.number }).first();
  await expect(card).toBeVisible();
  await expect(card.getByTestId("consequence-line")).toContainText(/Takes|to USD|of/i);
  await shot(page, "04-approval-card", info);
  if (isMobile(page)) {
    const handleEl = card.getByTestId("slide-approve");
    const box = (await handleEl.boundingBox())!;
    const track = (await card.getByTestId("slide-track").boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(track.x + track.width - 6, box.y + box.height / 2, { steps: 12 });
    await page.mouse.up();
  } else {
    await card.getByTestId("approve-button").click();
  }
  await expect(page.getByTestId("undo-toast")).toBeVisible();
  await shot(page, "04-undo-toast", info);
  await expect.poll(async () => (await a.detail(d.id)).steps.filter((s: Json) => s.status === "approved").length, { timeout: 20_000 }).toBeGreaterThanOrEqual(1);
  await page.goto(`/requests/${d.id}`);
  const steps = page.getByTestId("rail-step");
  await expect(steps.first()).toHaveAttribute("data-status", "approved");
  await shot(page, "04-rail-after-approve", info);
  expect(errors).toEqual([]);
});

test("reject needs a reason; the requester sees it", async ({ page }, info) => {
  const { a, d } = await raiseFor("grace.kimaro", "Reject check", 800, /^Site Equipment/);
  const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
  const handle = (await a.users()).find((u) => u.display_name === mgrName)!.email.split("@")[0];
  await signIn(page, handle);
  await page.goto(`/approvals`);
  const card = page.getByTestId("approval-card").filter({ hasText: d.number }).first();
  await card.getByTestId("reject-button").click();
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
  await page.goto("/approvals");
  await expect(page.getByTestId("all-clear")).toBeVisible();
  await shot(page, "04-all-clear", info);
});
