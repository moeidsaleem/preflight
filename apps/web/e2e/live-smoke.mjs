import { chromium } from '@playwright/test'
const who = process.argv[2] ?? 'nadia.frost'
const paths = (process.argv[3] ?? '/,/inbox,/requests,/dashboard,/projects,/finance,/delegation,/audit,/admin').split(',')
const b = await chromium.launch()
const ctx = await b.newContext({ storageState: `/tmp/state-${who}.json`, viewport: { width: 1440, height: 900 } })
const page = await ctx.newPage()
const problems = []
page.on('console', (m) => { if (m.type() === 'error') problems.push('console: ' + m.text().slice(0, 200)) })
page.on('pageerror', (e) => problems.push('pageerror: ' + e.message.slice(0, 200)))
page.on('response', (r) => { if (r.status() >= 400 && !r.url().includes('favicon')) problems.push(`${r.status()} ${r.request().method()} ${r.url().replace('http://localhost:5173', '')}`) })
for (const p of paths) {
  problems.push('--- ' + p)
  await page.goto('http://localhost:5173' + p)
  await page.waitForLoadState('networkidle').catch(() => {})
  await page.waitForTimeout(800)
  await page.screenshot({ path: `/tmp/live-${who}-${p.replace(/\W+/g, '_') || 'home'}.png` })
}
console.log(problems.join('\n'))
await b.close()
