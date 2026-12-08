import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { stateFile } from './setup'

test('SSE: a request submitted by someone else appears in the approver inbox without a reload', async ({ browser }) => {
  const mgr = await browser.newContext({ storageState: stateFile('emmanuel.kabila'), viewport: { width: 1440, height: 900 } })
  const page = await mgr.newPage()
  await page.goto('/inbox')
  await page.waitForLoadState('networkidle')
  const before = await page.getByRole('list', { name: 'Waiting approvals' }).getByRole('listitem').count().catch(() => 0)

  const leila = await browser.newContext({ storageState: stateFile('leila.haddad') })
  const base = 'http://localhost:8088/api/v1'
  const post = async (path: string, body?: unknown, extra: Record<string, string> = {}) => {
    const r = await leila.request.post(base + path, { data: body, headers: { 'Idempotency-Key': randomUUID(), ...extra } })
    return r.json()
  }
  const cats = await (await leila.request.get(base + '/categories')).json()
  const other = cats.find((c: { code: string }) => c.code === 'OTHER' || c.code === 'other') ?? cats.find((c: { requires_tag: string | null; is_it: boolean }) => !c.requires_tag && !c.is_it)
  const draft = await post('/requests', { title: 'Playwright live: SSE push ' + Date.now(), category_id: other.id, amount: { amount_minor: 45000, currency: 'USD' }, term_months: 1, no_quote_reason: 'Official fee, no quote issued' })
  expect(draft.id).toBeTruthy()
  const sub = await post(`/requests/${draft.id}/submit`, undefined, { 'If-Match': String(draft.version) })
  expect(sub.status).toMatch(/submitted|in_review/)

  await expect.poll(async () => page.getByRole('list', { name: 'Waiting approvals' }).getByRole('listitem').count(), { timeout: 20_000 }).toBeGreaterThan(before)
  await mgr.close()
  await leila.close()
})
