import { chromium } from '@playwright/test'
const base = 'http://localhost:5173'
const b = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] })
const shots = [
  ['tom.becker', '/finance', 'finance'], ['karim.saleh', '/admin', 'admin'], ['karim.saleh', '/admin?tab=users', 'admin-users'], ['elena.petrova', '/audit', 'audit'],
  ['nadia.frost', '/projects', 'projects'], ['nadia.frost', '/delegation', 'delegation'], ['leila.haddad', '/requests/new', 'wizard'], ['nadia.frost', '/requests', 'requests'],
]
for (const [who, path, name] of shots) {
  const ctx = await b.newContext({ storageState: `/tmp/pf-live-${who}.json`, viewport: { width: 1440, height: 900 } })
  const page = await ctx.newPage()
  await page.goto(base + path); await page.waitForLoadState('networkidle'); await page.waitForTimeout(900)
  await page.screenshot({ path: `/tmp/L-${name}.png` })
  await ctx.close()
}
await b.close()
