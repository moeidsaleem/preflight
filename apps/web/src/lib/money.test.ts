import { describe, expect, it } from 'vitest'
import { formatNumber, formatUsd, splitAmount, toMinor, toUsdMinor } from './money'

describe('money', () => {
  it('keeps integer minor units, two decimals for every supported currency', () => {
    expect(toMinor(12.34, 'USD')).toBe(1234)
    expect(toMinor(35_000_000, 'CDF')).toBe(3_500_000_000)
    expect(toMinor(0.1 + 0.2, 'USD')).toBe(30)
  })
  it('converts to USD cents at a locked rate without float drift', () => {
    expect(toUsdMinor({ amount_minor: 3_500_000_000, currency: 'CDF' }, 0.00035)).toBe(1_225_000)
    expect(toUsdMinor({ amount_minor: 100_000, currency: 'USD' }, 1)).toBe(100_000)
  })
  it('formats with western digits and tabular grouping', () => {
    expect(formatNumber(123456789, 'USD')).toBe('1,234,567.89')
    expect(formatNumber(3_500_000_000, 'CDF')).toBe('35,000,000.00')
    expect(formatUsd(432_000_00)).toBe('432,000')
    expect(formatUsd(1_250_000_000, { compact: true })).toMatch(/12\.5M/)
  })
  it('splits cents for the smaller fraction', () => {
    expect(splitAmount(1234, 'USD')).toEqual({ whole: '12', frac: '.34' })
    expect(splitAmount(500000, 'TZS')).toEqual({ whole: '5,000', frac: '.00' })
  })
})
