// Captures real screenshots of the running app (desktop 1440 and mobile 390, light and dark)
// into apps/docs/public/screenshots. Usage: BASE_URL=http://localhost:8088 node scripts/screenshots.mjs [name-filter]
import fs from 'node:fs';
import path from 'node:path';
import { chromium } from 'playwright';
import { siteRoot } from './lib.mjs';
import { shots, viewports, themes } from './screenshots.config.mjs';

const BASE = (process.env.BASE_URL ?? 'http://localhost:8088').replace(/\/$/, '');
const PASSWORD = process.env.DEMO_PASSWORD ?? 'preflight';
const filter = process.argv[2];
const MOCK = process.env.MODE === 'mock'; // apps/web with VITE_MOCK=1: sign in by setting the mock user
const out = path.join(siteRoot, 'public/screenshots');
fs.mkdirSync(out, { recursive: true });

async function signIn(page, handle) {
  if (MOCK) {
    await page.context().addInitScript((email) => { try { localStorage.setItem('pf-mock-user', email); } catch {} }, `${handle}@orvane.example`);
    await page.goto(BASE + '/', { waitUntil: 'networkidle' });
    return;
  }
  await page.goto(`${BASE}/auth/login?login_hint=${encodeURIComponent(handle)}`);
  await page.waitForURL(/\/realms\/preflight\//, { timeout: 30_000 });
  const user = page.locator('#username');
  if (await user.count()) await user.fill(handle);
  await page.locator('#password').fill(PASSWORD);
  await Promise.all([page.waitForURL((u) => u.href.startsWith(BASE), { timeout: 30_000 }), page.locator('#kc-login').click()]);
  await page.waitForLoadState('networkidle');
}

const browser = await chromium.launch();
let n = 0;
const failures = [];
for (const vp of viewports) {
  for (const theme of themes) {
    const personas = [...new Set(shots.map((s) => s.persona))];
    for (const persona of personas) {
      const ctx = await browser.newContext({ viewport: { width: vp.width, height: vp.height }, colorScheme: theme, reducedMotion: 'reduce', deviceScaleFactor: 2 });
      const page = await ctx.newPage();
      try {
        if (persona) await signIn(page, persona);
        for (const s of shots.filter((x) => x.persona === persona && (!filter || x.name.includes(filter)))) {
          try {
            await page.goto(BASE + s.path, { waitUntil: 'networkidle' });
            await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
            if (s.prepare) await s.prepare(page);
            await page.waitForTimeout(400);
            await page.screenshot({ path: path.join(out, `${s.name}-${vp.key}-${theme}.png`) });
            n++;
          } catch (e) { failures.push(`${s.name} ${vp.key} ${theme}: ${e.message.split('\n')[0]}`); }
        }
      } catch (e) { failures.push(`sign-in ${persona} ${vp.key} ${theme}: ${e.message.split('\n')[0]}`); }
      await ctx.close();
    }
  }
}
await browser.close();
console.log(`screenshots: ${n} captured${failures.length ? `, ${failures.length} failed:\n  ${failures.join('\n  ')}` : ''}`);
process.exit(failures.length ? 1 : 0);
