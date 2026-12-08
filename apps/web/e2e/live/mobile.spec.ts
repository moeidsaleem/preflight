import { expect, test } from '@playwright/test'
import { stateFile } from './setup'

const phone = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, hasTouch: true, isMobile: true }
const pages: [string, string][] = [['nadia.frost', '/'], ['nadia.frost', '/inbox'], ['nadia.frost', '/requests'], ['leila.haddad', '/requests/new'], ['nadia.frost', '/dashboard'], ['tom.becker', '/finance'], ['nadia.frost', '/projects'], ['nadia.frost', '/delegation'], ['karim.saleh', '/admin'], ['elena.petrova', '/audit']]

for (const [who, path] of pages) {
  test(`phone, real data: ${path} fits the screen`, async ({ browser }) => {
    const ctx = await browser.newContext({ storageState: stateFile(who), ...phone })
    const page = await ctx.newPage()
    await page.goto(path)
    await page.waitForLoadState('networkidle')
    await page.waitForTimeout(800)
    const m = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth }))
    expect(m.sw, `scrollWidth ${m.sw} vs ${m.cw}`).toBeLessThanOrEqual(m.cw + 1)
    await ctx.close()
  })
}

test('phone: slide and hold approves a request on the deck, undo returns it', async ({ browser }) => {
  const ctx = await browser.newContext({ storageState: stateFile('nadia.frost'), ...phone })
  const page = await ctx.newPage()
  await page.goto('/inbox')
  const track = page.getByTestId('slide-track')
  await expect(track).toBeVisible({ timeout: 15_000 })
  const thumb = page.getByTestId('slide-approve')
  const t = (await track.boundingBox())!
  const h = (await thumb.boundingBox())!
  await page.mouse.move(h.x + h.width / 2, h.y + h.height / 2)
  await page.mouse.down()
  await page.mouse.move(t.x + t.width - 8, h.y + h.height / 2, { steps: 14 })
  await page.waitForTimeout(1100)
  await page.mouse.up()
  const toast = page.getByTestId('undo-toast')
  await expect(toast).toBeVisible()
  await toast.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText('Approval withdrawn')).toBeVisible()
  await ctx.close()
})
