import type { Currency, Money } from '@/data/types'

/** Minor-unit exponent per currency. CDF and TZS are used without fractions in practice. */
export const EXPONENT: Record<Currency, number> = { USD: 2, AED: 2, CDF: 0, TZS: 0, KES: 2, ZAR: 2 }
export const CURRENCIES: Currency[] = ['USD', 'AED', 'CDF', 'TZS', 'KES', 'ZAR']

/** Illustrative rates, USD per 1 unit. Used by the mock adapter and the wizard preview only. */
export const MOCK_RATES: Record<Currency, number> = {
  USD: 1,
  AED: 0.27229,
  CDF: 0.00035,
  TZS: 0.00038,
  KES: 0.00775,
  ZAR: 0.0551,
}

export function toMinor(value: number, currency: Currency): number {
  return Math.round(value * 10 ** EXPONENT[currency])
}

export function fromMinor(minor: number, currency: Currency): number {
  return minor / 10 ** EXPONENT[currency]
}

export function usdOf(amount: Money, rate: number): number {
  // USD minor units (cents) from local minor units at a locked rate.
  const major = fromMinor(amount.minor, amount.currency)
  return Math.round(major * rate * 100)
}

export function formatNumber(minor: number, currency: Currency, locale = 'en-US'): string {
  const exp = EXPONENT[currency]
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: exp,
    maximumFractionDigits: exp,
    numberingSystem: 'latn',
  }).format(minor / 10 ** exp)
}

export function formatUsd(cents: number, opts: { compact?: boolean; locale?: string } = {}): string {
  const { compact, locale = 'en-US' } = opts
  if (compact && Math.abs(cents) >= 100_000_00) {
    return new Intl.NumberFormat(locale, {
      notation: 'compact',
      maximumFractionDigits: 1,
      numberingSystem: 'latn',
    }).format(cents / 100)
  }
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
    numberingSystem: 'latn',
  }).format(cents / 100)
}

export function splitAmount(minor: number, currency: Currency): { whole: string; frac: string } {
  const exp = EXPONENT[currency]
  const text = formatNumber(minor, currency)
  if (exp === 0) return { whole: text, frac: '' }
  const i = text.lastIndexOf('.')
  return { whole: text.slice(0, i), frac: text.slice(i) }
}
