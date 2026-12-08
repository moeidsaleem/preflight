import type { Currency, Money } from '@/api/types'

/** Minor-unit exponent per currency. ISO 4217 gives all six used here two decimals, and the API stores them that way. */
export const EXPONENT: Record<string, number> = { USD: 2, AED: 2, CDF: 2, TZS: 2, KES: 2, ZAR: 2 }
export const CURRENCIES: Currency[] = ['USD', 'AED', 'CDF', 'TZS', 'KES', 'ZAR']

/** Illustrative rates, USD per 1 unit. Fallback when the rate list has not loaded; the server's locked rate is authoritative. */
export const FALLBACK_RATES: Record<string, number> = {
  USD: 1, AED: 0.2723, CDF: 0.00035, TZS: 0.00039, KES: 0.00775, ZAR: 0.056,
}

const exp = (c: string) => EXPONENT[c] ?? 2

export function toMinor(value: number, currency: string): number {
  return Math.round(value * 10 ** exp(currency))
}
export function fromMinor(minor: number, currency: string): number {
  return minor / 10 ** exp(currency)
}
/** USD cents from local minor units at a rate (USD per unit). Display preview only; the server locks the real figure. */
export function toUsdMinor(m: Money, usdPerUnit: number): number {
  return Math.round(fromMinor(m.amount_minor, m.currency) * usdPerUnit * 100)
}

export function formatNumber(minor: number, currency: string, locale = 'en-US'): string {
  const e = exp(currency)
  return new Intl.NumberFormat(locale, { minimumFractionDigits: e, maximumFractionDigits: e, numberingSystem: 'latn' }).format(minor / 10 ** e)
}
export function formatUsd(cents: number, opts: { compact?: boolean; locale?: string } = {}): string {
  const { compact, locale = 'en-US' } = opts
  if (compact && Math.abs(cents) >= 10_000_000) {
    return new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1, numberingSystem: 'latn' }).format(cents / 100)
  }
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 0, numberingSystem: 'latn' }).format(cents / 100)
}
export function splitAmount(minor: number, currency: string): { whole: string; frac: string } {
  const text = formatNumber(minor, currency)
  if (exp(currency) === 0) return { whole: text, frac: '' }
  const i = text.lastIndexOf('.')
  return { whole: text.slice(0, i), frac: text.slice(i) }
}
