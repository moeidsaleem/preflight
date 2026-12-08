import { assign, createMachine, fromPromise } from 'xstate'
import type { Category, Extraction } from '@/api/types'

export interface WizardCtx {
  category: Category | null
  projectId: string | null
  title: string
  vendor: string
  description: string
  amount: string
  currency: string
  termMonths: string
  perMonth: boolean
  recurring: boolean
  renewalDate: string
  quote: { name: string; size: number; file?: File } | null
  extraction: Extraction | null
  extracting: boolean
  noQuoteReason: string
  sensitive: boolean
  afterTheFact: boolean
  error: string | null
  draftId: string | null
  draftVersion: number | null
}

export type WizardEvent =
  | { type: 'NEXT' }
  | { type: 'BACK' }
  | { type: 'GO'; to: string }
  | { type: 'SET'; field: keyof WizardCtx; value: unknown }
  | { type: 'CATEGORY'; category: Category }
  | { type: 'UPLOAD'; file: File }
  | { type: 'CLEAR_QUOTE' }
  | { type: 'ERROR'; message: string }

export const initialCtx = (currency = 'USD'): WizardCtx => ({
  category: null, projectId: null, title: '', vendor: '', description: '', amount: '', currency, termMonths: '1', perMonth: false, recurring: false, renewalDate: '',
  quote: null, extraction: null, extracting: false, noQuoteReason: '', sensitive: false, afterTheFact: false, error: null, draftId: null, draftVersion: null,
})

export const STEPS = ['category', 'target', 'amount', 'quote', 'review'] as const
export type StepId = (typeof STEPS)[number]

const num = (s: string) => Number(s.replace(/,/g, ''))

export const guards = {
  hasCategory: (c: WizardCtx) => !!c.category,
  /** Categories that require a project or a trip must have one chosen. */
  hasTarget: (c: WizardCtx) => !c.category?.requires_tag || !!c.projectId,
  hasAmount: (c: WizardCtx) => num(c.amount) > 0 && c.title.trim().length >= 3 && Number.isInteger(num(c.termMonths)) && num(c.termMonths) >= 1 && num(c.termMonths) <= 120,
  /** A quote is attached, or there is a stated reason none exists (a visa fee has no quote). */
  hasQuoteOrReason: (c: WizardCtx) => !!c.quote || c.noQuoteReason.trim().length >= 3,
}

export interface WizardInput { extract?: (file: File) => Promise<Extraction | null> }

export function createWizardMachine(input: WizardInput = {}) {
  return createMachine({
    types: {} as { context: WizardCtx; events: WizardEvent },
    id: 'wizard',
    context: initialCtx(),
    initial: 'category',
    on: {
      SET: { actions: assign(({ context, event }) => ({ ...context, [event.field]: event.value, error: null }) as WizardCtx) },
      ERROR: { actions: assign({ error: ({ event }) => event.message }) },
      CATEGORY: { actions: assign(({ event }) => ({ category: event.category, projectId: null, error: null })) },
      CLEAR_QUOTE: { actions: assign({ quote: null, extraction: null }) },
      UPLOAD: {
        target: '.quote.extracting',
        actions: assign(({ event }) => ({ quote: { name: event.file.name, size: event.file.size, file: event.file }, extraction: null, noQuoteReason: '' })),
      },
    },
    states: {
      category: { on: { NEXT: { target: 'target', guard: ({ context }) => guards.hasCategory(context) } } },
      target: {
        on: {
          NEXT: { target: 'amount', guard: ({ context }) => guards.hasTarget(context) },
          BACK: 'category',
        },
      },
      amount: {
        on: {
          NEXT: { target: 'quote', guard: ({ context }) => guards.hasAmount(context) },
          BACK: 'target',
        },
      },
      quote: {
        initial: 'idle',
        on: {
          NEXT: { target: 'review', guard: ({ context }) => guards.hasQuoteOrReason(context) },
          BACK: 'amount',
        },
        states: {
          idle: {},
          extracting: {
            entry: assign({ extracting: true }),
            exit: assign({ extracting: false }),
            invoke: {
              src: fromPromise<Extraction | null, { file: File | undefined }>(async ({ input: i }) => (i.file && input.extract ? input.extract(i.file) : null)),
              input: ({ context }) => ({ file: context.quote?.file }),
              onDone: {
                target: 'idle',
                actions: assign(({ context, event }) => {
                  const x = event.output
                  if (!x) return {}
                  const f = x.fields
                  return {
                    extraction: x,
                    vendor: context.vendor || f.supplier?.value || '',
                    amount: context.amount || (f.amount?.value ? String(f.amount.value.amount_minor / 10 ** (['CDF', 'TZS'].includes(f.amount.value.currency) ? 0 : 2)) : ''),
                    currency: f.amount?.value?.currency ?? context.currency,
                    termMonths: f.term_months?.value && context.termMonths === '1' ? String(f.term_months.value) : context.termMonths,
                    perMonth: f.term_months?.value ? true : context.perMonth,
                  }
                }),
              },
              onError: { target: 'idle', actions: assign({ error: () => 'The quote could not be read. Enter the details by hand.' }) },
            },
          },
        },
      },
      review: { on: { BACK: 'quote', GO: [{ guard: ({ event }) => event.to === 'category', target: 'category' }, { guard: ({ event }) => event.to === 'amount', target: 'amount' }, { guard: ({ event }) => event.to === 'quote', target: 'quote' }] } },
    },
  })
}
