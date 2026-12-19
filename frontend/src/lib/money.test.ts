import { describe, expect, it } from 'vitest'
import {
  currencyDecimals,
  currencySymbol,
  formatMoney,
  formatMoneyRange,
  formatSignedMoney,
  minorToDecimalString,
  moneyInputText,
  parseMoney,
} from './money'

/** The 示例之旅: JPY locally, settled in CNY — both yen, so both get a prefix. */
const jpyCny = { local_currency: 'JPY', settle_currency: 'CNY' }
const jpyOnly = { local_currency: 'JPY', settle_currency: 'JPY' }
const cnyOnly = { local_currency: 'CNY', settle_currency: 'CNY' }
const jpyGbp = { local_currency: 'JPY', settle_currency: 'GBP' }
const usdEur = { local_currency: 'USD', settle_currency: 'EUR' }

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

describe('parseMoney', () => {
  it('reads whole units for a currency with no minor digits (JPY)', () => {
    expect(parseMoney('230', 'JPY')).toBe(230)
    expect(parseMoney('36,000', 'JPY')).toBe(36000)
    expect(parseMoney('1，200', 'JPY')).toBe(1200)
    expect(parseMoney(' 4500 ', 'JPY')).toBe(4500)
    expect(parseMoney('0', 'JPY')).toBe(0)
    expect(parseMoney('12.5', 'JPY')).toBeNull()
    expect(parseMoney('12.0', 'JPY')).toBeNull()
  })

  it('reads up to two decimals for CNY, exactly', () => {
    expect(parseMoney('12.50', 'CNY')).toBe(1250)
    expect(parseMoney('12.5', 'CNY')).toBe(1250)
    expect(parseMoney('128.5', 'CNY')).toBe(12850)
    expect(parseMoney('0.07', 'CNY')).toBe(7)
    expect(parseMoney('0.1', 'CNY')).toBe(10)
    expect(parseMoney('1,234.56', 'CNY')).toBe(123456)
    expect(parseMoney('1.234', 'CNY')).toBeNull()
    expect(parseMoney('1.005', 'CNY')).toBeNull()
  })

  it('reads up to three decimals for KWD', () => {
    expect(parseMoney('1.001', 'KWD')).toBe(1001)
    expect(parseMoney('2.5', 'KWD')).toBe(2500)
    expect(parseMoney('0.0001', 'KWD')).toBeNull()
  })

  it('rejects malformed input', () => {
    for (const bad of ['', ' ', 'abc', '-3', '+3', '1e3', '12.', '.5', '1.2.3', '¥100', '12 元', '0x10', 'Infinity'])
      expect(parseMoney(bad, 'CNY'), bad).toBeNull()
  })

  it('rejects amounts too large to hold exactly', () => {
    expect(parseMoney('9007199254740991', 'JPY')).toBe(9007199254740991)
    expect(parseMoney('9007199254740992', 'JPY')).toBeNull()
    expect(parseMoney('90071992547409.92', 'CNY')).toBeNull()
  })

  it('round-trips with moneyInputText', () => {
    expect(moneyInputText({ amount: 12850, currency: 'CNY' })).toBe('128.50')
    expect(parseMoney(moneyInputText({ amount: 12850, currency: 'CNY' }), 'CNY')).toBe(12850)
    expect(moneyInputText({ amount: 1001, currency: 'KWD' })).toBe('1.001')
    expect(moneyInputText(null)).toBe('')
  })
})

describe('currencySymbol', () => {
  it('writes ¥ when only one of JPY and CNY is in the book', () => {
    expect(currencySymbol('JPY', jpyOnly)).toBe('¥')
    expect(currencySymbol('JPY', jpyGbp)).toBe('¥')
    expect(currencySymbol('CNY', cnyOnly)).toBe('¥')
  })

  it('writes JP¥ and CN¥ when both are', () => {
    expect(currencySymbol('JPY', jpyCny)).toBe('JP¥')
    expect(currencySymbol('CNY', jpyCny)).toBe('CN¥')
    expect(currencySymbol('CNY', { local_currency: 'CNY', settle_currency: 'JPY' })).toBe('CN¥')
  })

  it('keeps a prefix for a yen amount in a book that uses the other yen', () => {
    expect(currencySymbol('JPY', cnyOnly)).toBe('JP¥')
    expect(currencySymbol('CNY', jpyOnly)).toBe('CN¥')
  })

  it('leaves other currencies to Intl', () => {
    expect(currencySymbol('GBP', jpyCny)).toBeNull()
    expect(currencySymbol('JPY', usdEur)).toBe('¥')
  })
})

describe('formatMoney', () => {
  it('adds the symbol and thousands separators', () => {
    expect(formatMoney({ amount: 13200, currency: 'JPY' }, jpyOnly)).toBe('¥13,200')
    expect(formatMoney({ amount: 13200, currency: 'JPY' }, jpyCny)).toBe('JP¥13,200')
    expect(formatMoney({ amount: 123456789, currency: 'CNY' }, cnyOnly)).toBe('¥1,234,567.89')
    expect(formatMoney({ amount: 123456789, currency: 'CNY' }, jpyCny)).toBe('CN¥1,234,567.89')
    expect(formatMoney({ amount: 1999, currency: 'GBP' }, jpyGbp)).toBe('£19.99')
    expect(formatMoney({ amount: 1999, currency: 'USD' }, usdEur)).toBe('US$19.99')
  })

  it('keeps cents exact for amounts a float would round', () => {
    // 0.1 + 0.2 style problems must not appear.
    expect(formatMoney({ amount: 30, currency: 'CNY' }, cnyOnly)).toBe('¥0.30')
    expect(formatMoney({ amount: 900719925474099, currency: 'CNY' }, cnyOnly)).toBe('¥9,007,199,254,740.99')
  })
})

describe('formatSignedMoney', () => {
  it('always shows the sign, except for zero', () => {
    expect(formatSignedMoney({ amount: 1230, currency: 'CNY' }, cnyOnly)).toBe('+¥12.30')
    expect(formatSignedMoney({ amount: -1230, currency: 'CNY' }, cnyOnly)).toBe('-¥12.30')
    expect(formatSignedMoney({ amount: 0, currency: 'CNY' }, cnyOnly)).toBe('¥0.00')
    expect(formatSignedMoney({ amount: -1230, currency: 'CNY' }, jpyCny)).toBe('-CN¥12.30')
  })
})

describe('formatMoneyRange', () => {
  it('shows a range with one symbol', () => {
    expect(formatMoneyRange({ min: 210000, max: 250000, currency: 'JPY' }, jpyCny)).toBe('JP¥210,000–250,000')
    expect(formatMoneyRange({ min: 210000, max: 250000, currency: 'JPY' }, jpyOnly)).toBe('¥210,000–250,000')
    expect(formatMoneyRange({ min: 10050, max: 20000, currency: 'CNY' }, cnyOnly)).toBe('¥100.50–200.00')
  })

  it('collapses to one figure when min equals max', () => {
    expect(formatMoneyRange({ min: 4800, max: 4800, currency: 'JPY' }, jpyCny)).toBe('JP¥4,800')
  })
})
