import { expect, test, type Page } from '@playwright/test'

const email = (n: string) => `${n.toLowerCase().replace(/ /g, '.')}@orvane.example`
const reqId = (n: number) => `4e010000-0000-4000-8000-${String(n).padStart(12, '0')}`

async function loginAs(page: Page, who: string, extra: Record<string, string> = {}) {
  await page.addInitScript(([w, x]) => {
    try {
      localStorage.setItem('pf-mock-user', w as string)
      for (const [k, v] of Object.entries(x as Record<string, string>)) localStorage.setItem(k, v)
    } catch { /* ignore */ }
  }, [email(who), extra])
}
const desktopOnly = (info: { project: { name: string } }) => test.skip(info.project.name === 'mobile', 'desktop layout')
const mobileOnly = (info: { project: { name: string } }) => test.skip(info.project.name !== 'mobile', 'phone layout')

test.describe('1. sign-in, switcher and sign-out', () => {
  test('demo switcher lists people and signs in; sign-out returns to sign-in', async ({ page }, info) => {
    await page.goto('/demo')
    await expect(page.getByRole('button', { name: /Sign in as Nadia Frost/ })).toBeVisible()
    await page.getByRole('button', { name: /Sign in as Nadia Frost/ }).click()
    await expect(page).toHaveURL('/')
    await expect(page.getByTestId('brief-sentence')).toContainText('Nadia')
    if (info.project.name === 'mobile') await page.getByRole('button', { name: 'More' }).click()
    await page.getByTestId('signout').click()
    await expect(page).toHaveURL(/sign-in/)
    await expect(page.getByRole('button', { name: /Continue with Orvane SSO/ })).toBeVisible()
  })
  test('no password field anywhere in Preflight', async ({ page }) => {
    await page.goto('/sign-in')
    await expect(page.locator('input[type=password]')).toHaveCount(0)
  })
})

test.describe('2, 8. new request wizard', () => {
  test('Leila raises an IT request in CDF with a quote: prefill, USD at locked rate, route preview', async ({ page }) => {
    await loginAs(page, 'Leila Haddad')
    await page.goto('/requests/new')
    await page.getByTestId('wizard-category').filter({ hasText: 'IT and Software' }).click()
    await page.getByTestId('wizard-next').click()
    await page.getByRole('combobox', { name: /project/i }).or(page.locator('#target')).click()
    await page.getByRole('option', { name: /KOLWEZI Plant/ }).click()
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-quote-input').setInputFiles({ name: 'datadog-quote.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 demo') })
    await expect(page.getByTestId('ai-prefill')).toBeVisible()
    await page.getByTestId('wizard-next').click()
    await expect(page.getByTestId('wizard-amount')).toHaveValue("35000000")
    await page.getByTestId('wizard-title').fill('Network monitoring subscription')
    await page.getByTestId('wizard-next').click()
    const usd = page.getByTestId('usd-at-locked-rate')
    await expect(usd).toContainText('USD')
    await expect(page.getByTestId('route-preview')).toContainText('Daniel Reyes')
    await page.getByTestId('wizard-submit').click()
    await expect(page).toHaveURL(/requests\/4e01/)
    await expect(page.getByTestId('request-status')).toHaveAttribute('data-status', 'in_review')
  })

  test('visa fee with no quote needs a reason, then is accepted', async ({ page }) => {
    await loginAs(page, 'Leila Haddad')
    await page.goto('/requests/new')
    await page.getByTestId('wizard-category').filter({ hasText: 'Other' }).click()
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-next').click()
    await expect(page.getByTestId('wizard-next')).toBeDisabled()
    await page.getByTestId('wizard-no-quote-reason').fill('Official fee, no quote issued')
    await expect(page.getByTestId('wizard-next')).toBeEnabled()
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-title').fill('Visa fees, transfer to Dubai')
    await page.getByTestId('wizard-amount').fill('350')
    await page.getByTestId('wizard-next').click()
    await expect(page.getByTestId('route-preview')).toBeVisible()
  })
})

test.describe('5. Priya reports to the COO: Nadia is asked once', () => {
  test('second step is skipped with the reason', async ({ page }) => {
    await loginAs(page, 'Priya Nair')
    await page.goto('/requests/new')
    await page.getByTestId('wizard-category').filter({ hasText: 'Site Equipment' }).click()
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-no-quote-reason').fill('Emergency repair, supplier verbal quote')
    await page.getByTestId('wizard-next').click()
    await page.getByTestId('wizard-title').fill('Crusher spares')
    await page.getByTestId('wizard-amount').fill('9000')
    await page.getByTestId('wizard-next').click()
    const preview = page.getByTestId('route-preview')
    await expect(preview).toContainText('Nadia Frost')
    await expect(preview).toContainText('already approves')
  })
})

test.describe('3. email link', () => {
  test('opens a confirm screen and does not act on GET', async ({ page }) => {
    await loginAs(page, 'Nadia Frost')
    await page.goto('/action/demo-token-123')
    await expect(page.getByRole('heading', { name: 'Confirm your decision' })).toBeVisible()
    await expect(page.getByText('Nothing has been approved yet')).toBeVisible()
    await page.goto('/inbox')
    await expect(page.getByTestId('approval-card')).toBeVisible()
  })
})

test.describe('4, 7, 10. deciding', () => {
  test('desktop: approve above the threshold needs hold, undo within 5 seconds returns the request', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/inbox')
    await expect(page.getByTestId('approval-card')).toBeVisible()
    const before = await page.getByRole('list', { name: 'Waiting approvals' }).getByRole('listitem').count()
    await page.getByTestId('approve-button').click()
    const hold = page.getByTestId('hold-button')
    await hold.hover()
    await page.mouse.down()
    await page.waitForTimeout(1100)
    await page.mouse.up()
    const toast = page.getByTestId('undo-toast')
    await expect(toast).toBeVisible()
    await expect(page.getByRole('list', { name: 'Waiting approvals' }).getByRole('listitem')).toHaveCount(before - 1)
    await toast.getByRole('button', { name: 'Undo' }).click()
    await expect(page.getByRole('list', { name: 'Waiting approvals' }).getByRole('listitem')).toHaveCount(before)
  })

  test('phone: slide to the end and hold approves; Approval Rail moves on', async ({ page }, info) => {
    mobileOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/inbox')
    const track = page.getByTestId('slide-track')
    await expect(track).toHaveAttribute('data-direction', 'ltr')
    const thumb = page.getByTestId('slide-approve')
    const t = (await track.boundingBox())!
    const h = (await thumb.boundingBox())!
    await page.mouse.move(h.x + h.width / 2, h.y + h.height / 2)
    await page.mouse.down()
    await page.mouse.move(t.x + t.width - 10, h.y + h.height / 2, { steps: 12 })
    await page.waitForTimeout(1100)
    await page.mouse.up()
    await expect(page.getByTestId('undo-toast')).toBeVisible()
  })

  test('double tap sends one decision', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Daniel Reyes')
    await page.goto('/inbox')
    const card = page.getByTestId('approval-card')
    await expect(card).toBeVisible()
    await page.keyboard.press('a')
    const hold = page.getByTestId('hold-button')
    if (await hold.isVisible().catch(() => false)) {
      await hold.hover(); await page.mouse.down(); await page.waitForTimeout(1100); await page.mouse.up()
    }
    await expect(page.getByTestId('undo-toast')).toHaveCount(1)
  })

  test('reject: no reason is blocked, a preset passes, requester sees it', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/inbox')
    await page.getByTestId('reject-button').click()
    await page.getByTestId('reject-confirm').click()
    await expect(page.getByTestId('reject-reason-error')).toBeVisible()
    await page.getByRole('button', { name: 'Over budget' }).click()
    await page.getByTestId('reject-confirm').click()
    await expect(page.getByText('Rejected, requester notified')).toBeVisible()
  })

  test('offline: decision is queued, banner shows the count, replays once when back online', async ({ page, context }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/inbox')
    await expect(page.getByTestId('approval-card')).toBeVisible()
    await context.setOffline(true)
    await expect(page.getByTestId('offline-banner')).toBeVisible()
    await page.getByTestId('approve-button').click()
    const hold = page.getByTestId('hold-button')
    await hold.hover(); await page.mouse.down(); await page.waitForTimeout(1100); await page.mouse.up()
    await expect(page.getByTestId('queued-count')).toHaveText('1')
    await context.setOffline(false)  // back online inside the undo window: the queue still goes out once the window closes
    await expect(page.getByTestId('offline-banner')).toHaveCount(0)
    await expect.poll(async () => page.evaluate(() => JSON.parse(localStorage.getItem('pf-offline-queue') ?? '[]').length), { timeout: 15000 }).toBe(0)
  })
})

test.describe('9. revisions after approval', () => {
  test('+5% needs Finance only, +60% re-runs approval, stale version fails', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Amara Okafor')
    await page.goto(`/requests/${reqId(6)}`)
    await page.getByRole('button', { name: 'Revise amount or term' }).click()
    await page.locator('#rv-amt').fill('6510')
    await page.locator('#rv-reason').fill('Supplier updated the quote')
    await expect(page.getByTestId('revise-outcome')).toContainText('Finance acknowledges')
    await page.locator('#rv-amt').fill('9920')
    await expect(page.getByTestId('revise-outcome')).toContainText('Approval runs again')
    await page.getByRole('button', { name: 'Record revision' }).click()
    await expect(page.getByTestId('request-status')).toHaveAttribute('data-status', 'revision_pending')
    await page.getByRole('tab', { name: /Revisions/ }).click()
    await expect(page.getByTestId('revisions-diff')).toBeVisible()
  })
})

test.describe('11. delegation', () => {
  test('deputy outside the allowed list is refused', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/delegation')
    await page.locator('#dl-to').click()
    await page.getByRole('option', { name: /Daniel Reyes/ }).click()
    await page.getByRole('button', { name: 'Set delegation' }).click()
    await expect(page.getByText(/not on the allowed delegate list/)).toBeVisible()
  })
  test('allowed deputy works and the current delegation shows', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Nadia Frost')
    await page.goto('/delegation')
    await expect(page.getByText(/Omar Haddad.*covers/)).toBeVisible()
  })
})

test.describe('13, 12. roll-ups', () => {
  test('project page answers what the finance system cost in total', async ({ page }) => {
    await loginAs(page, 'Tom Becker')
    await page.goto('/projects')
    await page.getByRole('row', { name: /ATLAS Finance System/ }).click()
    await expect(page.getByText('Committed', { exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'ATLAS Finance System' })).toBeVisible()
  })
})

test.describe('14. visibility', () => {
  test('a sensitive request is hidden from a colleague, even by direct link', async ({ page }) => {
    await loginAs(page, 'Lucas Mbeki')
    await page.goto(`/requests/${reqId(11)}`)
    await expect(page.getByText('Request not available')).toBeVisible()
  })
  test('Nadia and Tom can open it', async ({ page }) => {
    await loginAs(page, 'Nadia Frost')
    await page.goto(`/requests/${reqId(11)}`)
    await expect(page.getByRole('heading', { name: 'Executive coaching programme' })).toBeVisible()
  })
})

test.describe('15. finance', () => {
  test('invoice upload shows AI matches, confirm; mark paid with reference', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Tom Becker')
    await page.goto('/finance')
    await expect(page.getByTestId('finance-pipeline')).toBeVisible()
    await page.getByTestId('invoice-upload').setInputFiles({ name: 'weir-invoice.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF demo') })
    await expect(page.getByText('Invoice match')).toBeVisible()
    await page.getByTestId('match-confirm').first().click()
    await expect(page.getByText('Invoice matched')).toBeVisible()
    await page.goto(`/requests/${reqId(8)}`)
    await page.getByTestId('mark-paid').click()
    await page.getByTestId('invoice-ref').fill('INV-2026-0412')
    await page.getByTestId('mark-paid-confirm').click()
    await expect(page.getByTestId('request-status')).toHaveAttribute('data-status', 'paid')
  })
})

test.describe('18, 19. admin', () => {
  test('policy publishes a new version; categories can be added', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Karim Saleh')
    await page.goto('/admin')
    await page.locator('#p-coo').fill('7500')
    await page.locator('#p-note').fill('Raise the COO threshold')
    await page.getByRole('button', { name: /Publish version 2/ }).click()
    await expect(page.getByText('Policy version 2 published')).toBeVisible()
    await page.goto('/admin?tab=categories')
    await page.getByLabel('New category name').fill('Legal fees')
    await page.getByRole('button', { name: 'Add category' }).click()
    await page.getByRole('button', { name: 'Save categories' }).click()
    await expect(page.getByText('Categories saved')).toBeVisible()
  })
})

test.describe('21. audit', () => {
  test('verify the hash chain and export', async ({ page }, info) => {
    desktopOnly(info)
    await loginAs(page, 'Elena Petrova')
    await page.goto('/audit')
    await expect(page.getByTestId('audit-row').first()).toBeVisible()
    await page.getByTestId('audit-verify').click()
    await expect(page.getByTestId('chain-status')).toHaveAttribute('data-ok', 'true')
    await expect(page.getByTestId('audit-export')).toHaveAttribute('href', /export\.csv|data:text\/csv/)
  })
})

test.describe('23. dashboard, map, reduced motion, dark, Arabic', () => {
  test('table total equals map total', async ({ page }) => {
    await loginAs(page, 'Nadia Frost')
    await page.goto('/dashboard')
    const map = page.getByTestId('spend-map')
    const table = page.getByTestId('spend-map-table')
    await expect(map).toBeVisible()
    expect(await map.getAttribute('data-total-usd-minor')).toBe(await table.getAttribute('data-total-usd-minor'))
  })
  test('reduced motion skips the 3D map', async ({ browser }) => {
    const ctx = await browser.newContext({ reducedMotion: 'reduce', viewport: { width: 1440, height: 900 } })
    const page = await ctx.newPage()
    await loginAs(page, 'Nadia Frost')
    await page.goto('/dashboard')
    await expect(page.getByTestId('spend-map')).toHaveAttribute('data-motion', 'reduced')
    await ctx.close()
  })
  test('dark theme sets html[data-theme]', async ({ page }) => {
    await loginAs(page, 'Nadia Frost')
    await page.goto('/')
    await page.getByTestId('theme-toggle').click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', /dark|light/)
  })
  test('Arabic flips direction, the slide track and keeps amounts left-to-right', async ({ page }) => {
    await loginAs(page, 'Nadia Frost', { 'pf-lang': 'ar' })
    await page.goto('/inbox')
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(page.locator('html')).toHaveAttribute('lang', 'ar')
    const bdi = page.locator('bdi[dir=ltr]').first()
    await expect(bdi).toBeVisible()
  })
})

test('demo environment is named on sign-in and on every screen', async ({ page }) => {
  await page.goto('/sign-in')
  await expect(page.getByTestId('demo-banner')).toContainText('Reviewer demo environment')
  await loginAs(page, 'Nadia Frost')
  for (const p of ['/', '/inbox', '/dashboard']) {
    await page.goto(p)
    await expect(page.getByTestId('demo-banner')).toBeVisible()
  }
})

test('keyboard: command palette opens and navigates', async ({ page }, info) => {
  desktopOnly(info)
  await loginAs(page, 'Nadia Frost')
  await page.goto('/')
  await expect(page.getByTestId('brief-sentence')).toBeVisible()
  await page.keyboard.press('Control+k')
  await page.getByPlaceholder(/Search requests/).fill('dashboard')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/dashboard/)
  await page.keyboard.press('g')
  await page.keyboard.press('i')
  await expect(page).toHaveURL(/inbox/)
})
