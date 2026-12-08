import { test, expect } from "@playwright/test";
import { signIn, signOut } from "../lib/auth";
import { BASE_URL } from "../lib/env";
import { watchConsole, shot, openAccountMenu } from "../lib/ui";

// Point 1: sign-in via Keycloak as each role; no password inside Preflight; sign-out.
const ROLES: [string, string][] = [
  ["leila.haddad", "requester"], ["amara.okafor", "manager"], ["daniel.reyes", "it_approver"], ["nadia.frost", "coo"],
  ["tom.becker", "finance"], ["karim.saleh", "admin"], ["elena.petrova", "auditor"],
];

test("preflight has no password field of its own", async ({ page }) => {
  await page.goto(BASE_URL + "/");
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  await shot(page, "01-signin-landing");
  await page.goto(`${BASE_URL}/auth/login`);
  await page.waitForURL(/\/realms\/preflight\//);
  await shot(page, "01-keycloak-login");
  await expect(page.locator("#kc-login")).toBeVisible();
});

for (const [handle, role] of ROLES) {
  test(`sign in and out as ${handle} (${role})`, async ({ page }) => {
    const errors = watchConsole(page);
    await signIn(page, handle);
    await openAccountMenu(page);
    await expect(page.getByTestId("user-menu")).toBeVisible();
    await expect(page.locator("input[type=password]")).toHaveCount(0);
    if (handle === "nadia.frost") await shot(page, "01-home-coo");
    await page.keyboard.press("Escape");
    await signOut(page);
    await page.goto(BASE_URL + "/requests");
    await expect(page).toHaveURL(/\/realms\/preflight\/|\/sign-in/);
    expect(errors, "console errors").toEqual([]);
  });
}

test("wrong password is refused by Keycloak", async ({ page }) => {
  await page.goto(`${BASE_URL}/auth/login`);
  await page.locator("#username").fill("nadia.frost");
  await page.locator("#password").fill("not-the-password");
  await page.locator("#kc-login").click();
  await expect(page.getByText(/Invalid username or password/i)).toBeVisible();
});
