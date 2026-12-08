import { chromium, devices } from '@playwright/test'
const base = 'http://localhost:5173'
const b = await chromium.launch()
const shots = [['nadia.frost', '/', 'm-home'], ['nadia.frost', '/inbox', 'm-inbox'], ['leila.haddad', '/requests/new', 'm-wizard'], ['tom.becker', '/finance', 'm-finance'], ['nadia.frost', '/requests', 'm-requests']]
for (const [who, path, name] of shots) {
  const ctx = await b.newContext({ storageState: `/tmp/pf-live-${who}.json`, viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, hasTouch: true, isMobile: true })
  const page = await ctx.newPage()
  await page.goto(base + path); await page.waitForLoadState('networkidle'); await page.waitForTimeout(900)
  await page.screenshot({ path: `/tmp/L-${name}.png` })
  await ctx.close()
}
await b.close()
