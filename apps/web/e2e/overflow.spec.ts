import { expect, test } from '@playwright/test'
const email = (n: string) => `${n.toLowerCase().replace(/ /g, '.')}@orvane.example`
const reqId = (n: number) => `4e010000-0000-4000-8000-${String(n).padStart(12, '0')}`
const pages: [string, string][] = [['Nadia Frost', '/'], ['Nadia Frost', '/inbox'], ['Priya Nair', '/requests'], ['Nadia Frost', `/requests/${reqId(1)}`], ['Amara Okafor', `/requests/${reqId(15)}`], ['Leila Haddad', '/requests/new'], ['Nadia Frost', '/dashboard'], ['Tom Becker', '/finance'], ['Daniel Reyes', '/projects'], ['Nadia Frost', '/delegation'], ['Karim Saleh', '/admin'], ['Elena Petrova', '/audit']]

test.describe('no horizontal page scroll on a phone', () => {
  for (const lang of ['en', 'ar']) for (const [who, path] of pages) {
    test(`${lang} ${path}`, async ({ page }, info) => {
      test.skip(info.project.name !== 'mobile', 'phone only')
      await page.addInitScript(([w, l]) => { localStorage.setItem('pf-mock-user', w as string); localStorage.setItem('pf-lang', l as string) }, [email(who), lang])
      await page.goto(path)
      await page.waitForLoadState('networkidle')
      await page.waitForTimeout(600)
      const over = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth }))
      expect(over.sw, `scrollWidth ${over.sw} vs ${over.cw}`).toBeLessThanOrEqual(over.cw + 1)
    })
  }
})
