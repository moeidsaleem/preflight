import { chromium } from '@playwright/test'
const who = process.argv[2] ?? 'nadia.frost'
const base = process.env.LIVE_BASE ?? 'http://localhost:8088'
const b = await chromium.launch()
const ctx = await b.newContext()
const page = await ctx.newPage()
await page.goto(`${base}/auth/login?login_hint=${who}@orvane.example`)
console.log('at', page.url())
await page.screenshot({ path: '/tmp/kc.png' })
const user = page.locator('#username')
if (await user.count()) { await user.fill(who); await page.locator('#password').fill('preflight'); await page.locator('#kc-login').click() }
await page.waitForLoadState('networkidle')
console.log('after', page.url())
const cookies = await ctx.cookies()
console.log(cookies.map((c) => c.name + '@' + c.domain).join(','))
await ctx.storageState({ path: `/tmp/state-${who}.json` })
await b.close()
