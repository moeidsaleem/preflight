import { createHash, randomBytes } from "node:crypto";
import type { Page } from "@playwright/test";
import { BASE_URL, KEYCLOAK_URL, PASSWORD } from "./env";

const tokens = new Map<string, { token: string; exp: number }>();

const CLIENT_ID = "preflight-mcp";
const REDIRECT_URI = "http://127.0.0.1:8787/callback";

const b64url = (b: Buffer) => b.toString("base64url");

/** Minimal cookie jar: name=value pairs from Set-Cookie, sent back on the next hop. */
function absorb(jar: Map<string, string>, res: Response) {
  for (const c of res.headers.getSetCookie()) {
    const [pair] = c.split(";");
    const i = pair.indexOf("=");
    jar.set(pair.slice(0, i).trim(), pair.slice(i + 1));
  }
}
const cookieHeader = (jar: Map<string, string>) => [...jar].map(([k, v]) => `${k}=${v}`).join("; ");

/**
 * Access token for a demo persona through the real authorization-code flow with PKCE:
 * the Keycloak login form is submitted exactly as a browser would (no password grant, which is disabled).
 */
export async function tokenFor(handle: string): Promise<string> {
  const hit = tokens.get(handle);
  if (hit && hit.exp > Date.now() + 30_000) return hit.token;
  const base = `${KEYCLOAK_URL}/realms/preflight/protocol/openid-connect`;
  const verifier = b64url(randomBytes(32));
  const challenge = b64url(createHash("sha256").update(verifier).digest());
  const authUrl = `${base}/auth?${new URLSearchParams({
    client_id: CLIENT_ID, response_type: "code", scope: "openid", redirect_uri: REDIRECT_URI,
    code_challenge: challenge, code_challenge_method: "S256", state: b64url(randomBytes(8)), login_hint: handle,
  })}`;
  const jar = new Map<string, string>();
  const page = await fetch(authUrl, { redirect: "manual" });
  absorb(jar, page);
  if (page.status !== 200) throw new Error(`login page for ${handle}: ${page.status}`);
  const html = await page.text();
  const action = html.match(/<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"/)?.[1]?.replace(/&amp;/g, "&");
  if (!action) throw new Error(`login form for ${handle} not found`);
  const login = await fetch(action, {
    method: "POST", redirect: "manual",
    headers: { "content-type": "application/x-www-form-urlencoded", cookie: cookieHeader(jar) },
    body: new URLSearchParams({ username: handle, password: PASSWORD, credentialId: "" }),
  });
  const loc = login.headers.get("location");
  if (login.status !== 302 || !loc?.startsWith(REDIRECT_URI)) throw new Error(`sign-in for ${handle}: ${login.status}`);
  const code = new URL(loc).searchParams.get("code");
  if (!code) throw new Error(`no code for ${handle}`);
  const res = await fetch(`${base}/token`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "authorization_code", client_id: CLIENT_ID, code, redirect_uri: REDIRECT_URI, code_verifier: verifier }),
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
