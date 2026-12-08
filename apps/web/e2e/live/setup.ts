import { chromium, type FullConfig } from '@playwright/test'

export const PEOPLE = ['nadia.frost', 'tom.becker', 'daniel.reyes', 'priya.nair', 'leila.haddad', 'emmanuel.kabila', 'karim.saleh', 'elena.petrova', 'omar.haddad', 'fatima.alzaabi', 'lucas.mbeki', 'grace.kimaro']
export const AUTH_BASE = process.env.LIVE_AUTH_BASE ?? 'http://localhost:8088'
export const stateFile = (h: string) => `/tmp/pf-live-${h}.json`

export default async function globalSetup(_: FullConfig) {
  const b = await chromium.launch()
  await Promise.all(PEOPLE.map(async (who) => {
    const ctx = await b.newContext()
    const page = await ctx.newPage()
    await page.goto(`${AUTH_BASE}/auth/login?login_hint=${who}@orvane.example`)
    const user = page.locator('#username')
    if (await user.count()) { await user.fill(who); await page.locator('#password').fill('preflight'); await page.locator('#kc-login').click() }
    await page.waitForURL(new RegExp(AUTH_BASE.replace(/[.]/g, '\\.') + '/.*'))
    await ctx.storageState({ path: stateFile(who) })
    await ctx.close()
  }))
  await b.close()
}
