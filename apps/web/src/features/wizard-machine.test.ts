import { describe, expect, it } from 'vitest'
import { createActor } from 'xstate'
import type { Category } from '@/api/types'
import { createWizardMachine, guards, initialCtx } from './wizard-machine'

const it_cat: Category = { code: 'it-sw', name: 'IT and Software', is_it: true, requires_tag: 'project' }
const other: Category = { code: 'other', name: 'Other', is_it: false, requires_tag: null }

function start() {
  const a = createActor(createWizardMachine({ extract: async () => ({ confidence: 0.9, fields: { supplier: { value: 'Datadog', confidence: 0.9 }, amount: { value: { amount_minor: 350000000, currency: 'CDF' }, confidence: 0.9 } } }) }))
  a.start()
  return a
}
const set = (a: ReturnType<typeof start>, field: string, value: unknown) => a.send({ type: 'SET', field: field as never, value })

describe('request wizard machine', () => {
  it('cannot leave the category step without a category', () => {
    const a = start()
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('category')).toBe(true)
  })

  it('requires a project when the category needs one', () => {
    const a = start()
    a.send({ type: 'CATEGORY', category: it_cat })
    a.send({ type: 'NEXT' })
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('target')).toBe(true)
    set(a, 'projectId', 'p1')
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('quote')).toBe(true)
  })

  it('skips the tag requirement for plain categories', () => {
    const a = start()
    a.send({ type: 'CATEGORY', category: other })
    a.send({ type: 'NEXT' })
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('quote')).toBe(true)
  })

  it('needs a positive amount, a title and a whole term in months', () => {
    expect(guards.hasAmount({ ...initialCtx(), title: 'Laptops', amount: '0' })).toBe(false)
    expect(guards.hasAmount({ ...initialCtx(), title: 'Laptops', amount: '100', termMonths: '1.5' })).toBe(false)
    expect(guards.hasAmount({ ...initialCtx(), title: 'Laptops', amount: '100', termMonths: '36' })).toBe(true)
  })

  it('accepts a quote or a stated reason for none (visa fee), nothing else', () => {
    expect(guards.hasQuoteOrReason(initialCtx())).toBe(false)
    expect(guards.hasQuoteOrReason({ ...initialCtx(), noQuoteReason: 'Official fee, no quote issued' })).toBe(true)
    expect(guards.hasQuoteOrReason({ ...initialCtx(), quote: { name: 'q.pdf', size: 10 } })).toBe(true)
  })

  it('walks the whole path to review', () => {
    const a = start()
    a.send({ type: 'CATEGORY', category: other })
    a.send({ type: 'NEXT' }); a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('quote')).toBe(true)
    set(a, 'noQuoteReason', 'Official fee, no quote issued')
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('amount')).toBe(true)
    set(a, 'title', 'Visa fees'); set(a, 'amount', '350')
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('review')).toBe(true)
  })

  it('prefills supplier, amount and currency from the quote and keeps hand edits', async () => {
    const a = start()
    a.send({ type: 'CATEGORY', category: other })
    a.send({ type: 'NEXT' }); a.send({ type: 'NEXT' })
    set(a, 'vendor', 'Typed by hand')
    a.send({ type: 'UPLOAD', file: new File(['x'], 'quote.pdf') })
    await new Promise((r) => setTimeout(r, 20))
    const c = a.getSnapshot().context
    expect(c.vendor).toBe('Typed by hand')
    expect(c.currency).toBe('CDF')
    expect(c.amount).toBe('3500000')
    expect(c.quote?.name).toBe('quote.pdf')
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('amount')).toBe(true)
  })
})

describe('wizard: AI reading refused by a daily cap', () => {
  const capErr = Object.assign(new Error('x'), { status: 429, type: 'ai_read_cap_user', detail: 'You have used your 20 AI readings for today.' })
  const startWith = (err: unknown) => {
    const a = createActor(createWizardMachine({ extract: async () => { throw err } }))
    a.start()
    a.send({ type: 'CATEGORY', category: { code: 'other', name: 'Other', is_it: false, requires_tag: null } })
    a.send({ type: 'NEXT' })
    a.send({ type: 'NEXT' })
    a.send({ type: 'UPLOAD', file: new File(['%PDF-'], 'q.pdf') })
    return a
  }
  const settle = () => new Promise((r) => setTimeout(r, 0))

  it('keeps the quote, shows the server sentence as a notice, and lets the person continue by hand', async () => {
    const a = startWith(capErr)
    await settle()
    const c = a.getSnapshot().context
    expect(c.extractNotice).toBe('You have used your 20 AI readings for today.')
    expect(c.error).toBeNull()
    expect(c.quote?.name).toBe('q.pdf')
    a.send({ type: 'NEXT' })
    expect(a.getSnapshot().matches('amount')).toBe(true)
  })

  it('clears the notice when the file is replaced or removed', async () => {
    const a = startWith(capErr)
    await settle()
    a.send({ type: 'CLEAR_QUOTE' })
    expect(a.getSnapshot().context.extractNotice).toBeNull()
  })

  it('any other failure keeps the generic message', async () => {
    const a = startWith(Object.assign(new Error('x'), { status: 502, type: 'extraction_failed' }))
    await settle()
    expect(a.getSnapshot().context.extractNotice).toBeNull()
    expect(a.getSnapshot().context.error).toMatch(/could not be read/)
  })
})
