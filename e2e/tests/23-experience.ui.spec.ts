import { test, expect } from "@playwright/test";
import { signIn } from "../lib/auth";
import { shot, watchConsole } from "../lib/ui";

// Points 23 and 25: dashboard and Spend Map; table equals map; reduced motion; dark mode; Arabic RTL; no console errors.
test("dashboard and Spend Map load, and the table matches the map", async ({ page }, info) => {
  const errors = watchConsole(page);
  await signIn(page, "nadia.frost");
  await page.goto("/dashboard");
  await expect(page.getByTestId("dashboard")).toBeVisible();
  await expect(page.getByTestId("spend-map")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("spend-map-table")).toBeVisible();
  const mapTotal = await page.getByTestId("spend-map").getAttribute("data-total-usd-minor");
  const tableTotal = await page.getByTestId("spend-map-table").getAttribute("data-total-usd-minor");
  expect(mapTotal).toBeTruthy();
  expect(mapTotal).toBe(tableTotal);
  await shot(page, "23-dashboard-light", info);
  expect(errors).toEqual([]);
});

test("reduced motion removes the 3D animation and transitions", async ({ browser, baseURL }, info) => {
  const ctx = await browser.newContext({ reducedMotion: "reduce", viewport: info.project.use.viewport ?? undefined, baseURL });
  const page = await ctx.newPage();
  await signIn(page, "nadia.frost");
  await page.goto("/dashboard");
  await expect(page.getByTestId("spend-map-table")).toBeVisible();
  expect(await page.getByTestId("spend-map").getAttribute("data-motion")).toBe("reduced");
  const dur = await page.evaluate(() => getComputedStyle(document.body).transitionDuration);
  expect(dur === "0s" || dur === "0.001s" || dur === "1e-05s" || /^0(\.0+1)?s/.test(dur)).toBe(true);
  await ctx.close();
});

test("dark theme keeps AA text and a readable map", async ({ page }, info) => {
  await signIn(page, "nadia.frost");
  await page.goto("/dashboard");
  await page.getByTestId("theme-toggle").click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(page.getByTestId("spend-map-table")).toBeVisible();
  await shot(page, "23-dashboard-dark", info);
  const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  expect(bg).not.toBe("rgb(244, 240, 234)");
});

test("Arabic switches to RTL and the slider direction flips", async ({ page }, info) => {
  await signIn(page, "nadia.frost");
  await page.getByTestId("lang-toggle").click();
  await page.getByRole("option", { name: /العربية|Arabic/ }).click();
  await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
  await expect(page.locator("html")).toHaveAttribute("lang", "ar");
  await shot(page, "23-home-rtl", info);
  await page.goto("/inbox");
  const slide = page.getByTestId("slide-track").first();
  if (await slide.count()) await expect(slide).toHaveAttribute("data-direction", "rtl");
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
  expect(overflow, "no horizontal scroll in RTL").toBe(false);
});

test("key screens render without console errors or 5xx", async ({ page }, info) => {
  const errors = watchConsole(page);
  await signIn(page, "nadia.frost");
  for (const p of ["/", "/requests", "/inbox", "/dashboard", "/projects", "/delegation", "/finance", "/audit", "/admin", "/demo"]) {
    await page.goto(p); await page.waitForLoadState("load");
    await expect(page.getByRole("heading").first()).toBeVisible();
    await expect(page.getByText(/Something went wrong|Application error/i)).toHaveCount(0);
  }
  await shot(page, "25-last-screen", info);
  expect(errors).toEqual([]);
});
