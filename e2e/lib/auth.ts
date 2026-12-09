import type { Page } from "@playwright/test";
import { BASE_URL, KEYCLOAK_URL, PASSWORD } from "./env";

const tokens = new Map<string, { token: string; exp: number }>();

/** Access token for a demo persona via the Keycloak direct grant (client preflight-mcp). */
export async function tokenFor(handle: string): Promise<string> {
  const hit = tokens.get(handle);
  if (hit && hit.exp > Date.now() + 30_000) return hit.token;
  const res = await fetch(`${KEYCLOAK_URL}/realms/preflight/protocol/openid-connect/token`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "password", client_id: "preflight-mcp", username: handle, password: PASSWORD, scope: "openid" }),
  });
  if (!res.ok) throw new Error(`token for ${handle}: ${res.status} ${await res.text()}`);
  const j = (await res.json()) as { access_token: string; expires_in: number };
  tokens.set(handle, { token: j.access_token, exp: Date.now() + j.expires_in * 1000 });
  return j.access_token;
}

/** Real Keycloak sign-in through the browser. Preflight itself never shows a password field. */
export async function signIn(page: Page, handle: string): Promise<void> {
  await page.goto(`${BASE_URL}/auth/login?login_hint=${encodeURIComponent(handle)}`);
  await page.waitForURL(/\/realms\/preflight\//, { timeout: 30_000 });
  const user = page.locator("#username");
  if (await user.count()) await user.fill(handle);
  await page.locator("#password").fill(PASSWORD);
  await Promise.all([page.waitForURL((u) => u.href.startsWith(BASE_URL), { timeout: 30_000 }), page.locator("#kc-login").click()]);
  await page.locator("main").first().waitFor({ timeout: 30_000 });
}

export async function signOut(page: Page): Promise<void> {
  const end = await page.evaluate(async () => {
    const r = await fetch("/auth/logout", { method: "POST", credentials: "include" });
    return ((await r.json()) as { end_session_url: string }).end_session_url;
  });
  await page.goto(end);
  await page.waitForLoadState("load");
}
