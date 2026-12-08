import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

const email = (n: string) => `${n.toLowerCase().replace(/ /g, '.')}@orvane.example`
const reqId = (n: number) => `4e010000-0000-4000-8000-${String(n).padStart(12, '0')}`
const pages: [string, string, string][] = [
  ['sign-in', '', '/sign-in'], ['demo', '', '/demo'],
  ['home', 'Nadia Frost', '/'], ['inbox', 'Nadia Frost', '/inbox'], ['requests', 'Priya Nair', '/requests'], ['detail', 'Nadia Frost', `/requests/${reqId(1)}`],
  ['revisions', 'Amara Okafor', `/requests/${reqId(15)}`], ['wizard', 'Leila Haddad', '/requests/new'], ['dashboard', 'Nadia Frost', '/dashboard'], ['finance', 'Tom Becker', '/finance'],
  ['projects', 'Daniel Reyes', '/projects'], ['delegation', 'Nadia Frost', '/delegation'], ['admin', 'Karim Saleh', '/admin'], ['audit', 'Elena Petrova', '/audit'],
]

for (const theme of ['light', 'dark']) {
  for (const [name, who, path] of pages) {
    test(`a11y ${theme}: ${name}`, async ({ page }) => {
      await page.addInitScript(([w, t]) => { try { if (w) localStorage.setItem('pf-mock-user', w as string); localStorage.setItem('pf-theme', t as string) } catch { /* ignore */ } }, [who ? email(who) : '', theme])
      await page.goto(path)
      await page.waitForLoadState('networkidle')
      await page.waitForTimeout(900)
      const res = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).disableRules(['scrollable-region-focusable']).analyze()
      const bad = res.violations.map((v) => `${v.id} (${v.impact}): ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ')} -- ${v.help}`)
      expect(bad, bad.join('\n')).toEqual([])
    })
  }
}
