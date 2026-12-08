#!/usr/bin/env node
// Signs in through Keycloak as a demo persona and prints the Cookie header value for Lighthouse.
//   node scripts/lighthouse-cookie.mjs nadia.frost
import { chromium } from "../e2e/node_modules/@playwright/test/index.mjs";
const base = (process.env.BASE_URL ?? "http://localhost:8088").replace(/\/$/, "");
const handle = process.argv[2] ?? "nadia.frost";
const b = await chromium.launch();
const p = await (await b.newContext()).newPage();
await p.goto(`${base}/auth/login?login_hint=${handle}`);
await p.waitForURL(/\/realms\/preflight\//);
await p.locator("#password").fill(process.env.DEMO_PASSWORD ?? "preflight");
await p.locator("#kc-login").click();
await p.waitForURL((u) => u.href.startsWith(base));
await p.locator("main").first().waitFor();
const cookies = await p.context().cookies(base);
console.log(cookies.map((c) => `${c.name}=${c.value}`).join("; "));
await b.close();
