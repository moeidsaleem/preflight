import { test, type Page } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

const OUT = process.env.SHOTS_DIR ?? join(process.cwd(), '../../docs/screenshots/web')
mkdirSync(OUT, { recursive: true })

const email = (n: string) => `${n.toLowerCase().replace(/ /g, '.')}@orvane.example`
const reqId = (n: number) => `4e010000-0000-4000-8000-${String(n).padStart(12, '0')}`

const pages: { name: string; as: string; path: string; ready?: string }[] = [
  { name: 'home', as: 'Nadia Frost', path: '/' },
  { name: 'inbox', as: 'Nadia Frost', path: '/inbox' },
  { name: 'requests', as: 'Priya Nair', path: '/requests' },
  { name: 'request-detail', as: 'Nadia Frost', path: `/requests/${reqId(1)}` },
  { name: 'request-revisions', as: 'Amara Okafor', path: `/requests/${reqId(15)}` },
  { name: 'wizard', as: 'Leila Haddad', path: '/requests/new' },
  { name: 'dashboard', as: 'Nadia Frost', path: '/dashboard' },
  { name: 'finance', as: 'Tom Becker', path: '/finance' },
  { name: 'projects', as: 'Daniel Reyes', path: '/projects' },
  { name: 'delegation', as: 'Nadia Frost', path: '/delegation' },
  { name: 'admin', as: 'Karim Saleh', path: '/admin' },
  { name: 'audit', as: 'Elena Petrova', path: '/audit' },
]

async function setup(page: Page, who: string | null, theme: string, lang = 'en') {
  await page.addInitScript(([w, t, l]) => {
    try {
      if (w) localStorage.setItem('pf-mock-user', w)
      else localStorage.removeItem('pf-mock-user')
      localStorage.setItem('pf-theme', t as string)
      localStorage.setItem('pf-lang', l as string)
    } catch { /* ignore */ }
  }, [who ? email(who) : null, theme, lang])
}

for (const theme of ['light', 'dark']) {
  test(`shots ${theme}: sign-in and demo`, async ({ page }, info) => {
    await setup(page, null, theme)
    for (const [name, path] of [['sign-in', '/sign-in'], ['demo', '/demo']] as [string, string][]) {
      await page.goto(path)
      await page.waitForLoadState('networkidle')
      await page.waitForTimeout(900)
      await page.screenshot({ path: join(OUT, `${name}-${info.project.name}-${theme}.png`), fullPage: name === 'demo' })
    }
  })
  for (const p of pages) {
    test(`shots ${theme}: ${p.name}`, async ({ page }, info) => {
      await setup(page, p.as, theme)
      await page.goto(p.path)
      await page.waitForLoadState('networkidle')
      await page.waitForTimeout(p.name === 'dashboard' ? 1800 : 700)
      await page.screenshot({ path: join(OUT, `${p.name}-${info.project.name}-${theme}.png`), fullPage: false })
    })
  }
}
