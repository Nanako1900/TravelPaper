import { describe, expect, it } from 'vitest'
import { amountText, parseAmount } from './amount'

describe('parseAmount', () => {
  it('reads whole yen and rejects decimals for JPY', () => {
    expect(parseAmount('36,000', 'JPY')).toBe(36000)
    expect(parseAmount(' 4500 ', 'JPY')).toBe(4500)
    expect(parseAmount('12.5', 'JPY')).toBeNull()
  })

  it('reads up to two decimals for CNY, exactly', () => {
    expect(parseAmount('128.5', 'CNY')).toBe(12850)
    expect(parseAmount('0.07', 'CNY')).toBe(7)
    expect(parseAmount('1.234', 'CNY')).toBeNull()
    expect(parseAmount('abc', 'CNY')).toBeNull()
    expect(parseAmount('-3', 'CNY')).toBeNull()
  })

  it('round-trips with amountText', () => {
    expect(amountText({ amount: 12850, currency: 'CNY' })).toBe('128.50')
    expect(amountText(null)).toBe('')
  })
})
