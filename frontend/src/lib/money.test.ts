import { describe, expect, it } from 'vitest'
import { currencyDecimals, formatMoney, formatMoneyRange, formatSignedMoney, minorToDecimalString } from './money'

describe('currencyDecimals', () => {
  it('follows ISO 4217 minor units', () => {
    expect(currencyDecimals('JPY')).toBe(0)
    expect(currencyDecimals('CNY')).toBe(2)
    expect(currencyDecimals('GBP')).toBe(2)
    expect(currencyDecimals('KWD')).toBe(3)
  })
})

describe('minorToDecimalString', () => {
  it('converts without floating point', () => {
    expect(minorToDecimalString(13200, 'JPY')).toBe('13200')
    expect(minorToDecimalString(123450, 'CNY')).toBe('1234.50')
    expect(minorToDecimalString(5, 'CNY')).toBe('0.05')
    expect(minorToDecimalString(-5, 'CNY')).toBe('-0.05')
    expect(minorToDecimalString(0, 'CNY')).toBe('0.00')
    expect(minorToDecimalString(1001, 'KWD')).toBe('1.001')
  })

  it('rejects non-integers', () => {
    expect(() => minorToDecimalString(1.5, 'CNY')).toThrow(RangeError)
  })
})

describe('formatMoney', () => {
  it('adds the symbol and thousands separators', () => {
    expect(formatMoney({ amount: 13200, currency: 'JPY' })).toBe('JP¥13,200')
    expect(formatMoney({ amount: 123456789, currency: 'CNY' })).toBe('¥1,234,567.89')
    expect(formatMoney({ amount: 1999, currency: 'GBP' })).toBe('£19.99')
  })

  it('keeps cents exact for amounts a float would round', () => {
    // 0.1 + 0.2 style problems must not appear.
    expect(formatMoney({ amount: 30, currency: 'CNY' })).toBe('¥0.30')
    expect(formatMoney({ amount: 900719925474099, currency: 'CNY' })).toBe('¥9,007,199,254,740.99')
  })
})

describe('formatSignedMoney', () => {
  it('always shows the sign, except for zero', () => {
    expect(formatSignedMoney({ amount: 1230, currency: 'CNY' })).toBe('+¥12.30')
    expect(formatSignedMoney({ amount: -1230, currency: 'CNY' })).toBe('-¥12.30')
    expect(formatSignedMoney({ amount: 0, currency: 'CNY' })).toBe('¥0.00')
  })
})

describe('formatMoneyRange', () => {
  it('shows a range with one symbol', () => {
    expect(formatMoneyRange({ min: 210000, max: 250000, currency: 'JPY' })).toBe('JP¥210,000–250,000')
    expect(formatMoneyRange({ min: 10050, max: 20000, currency: 'CNY' })).toBe('¥100.50–200.00')
  })

  it('collapses to one figure when min equals max', () => {
    expect(formatMoneyRange({ min: 4800, max: 4800, currency: 'JPY' })).toBe('JP¥4,800')
  })
})
