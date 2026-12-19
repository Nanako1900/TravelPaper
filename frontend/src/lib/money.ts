import type { Money, MoneyRange } from '@/api/types'

/**
 * Money formatting. Amounts are integers in the currency's minor unit
 * (data-model.md "Money"). We never divide into a float: the integer is turned
 * into an exact decimal string and handed to Intl, which accepts strings.
 *
 * Symbols follow the zh-CN locale: CNY → ¥, JPY → JP¥, USD → US$, GBP → £.
 * That keeps CNY and JPY distinguishable in a book that uses both.
 */

const LOCALE = 'zh-CN'
const formatters = new Map<string, Intl.NumberFormat>()

function formatter(currency: string, signDisplay: 'auto' | 'exceptZero'): Intl.NumberFormat {
  const key = `${currency}:${signDisplay}`
  let f = formatters.get(key)
  if (!f) {
    f = new Intl.NumberFormat(LOCALE, { style: 'currency', currency, signDisplay })
    formatters.set(key, f)
  }
  return f
}

/** Number of minor-unit digits for a currency (JPY 0, CNY 2, KWD 3). */
export function currencyDecimals(currency: string): number {
  return formatter(currency, 'auto').resolvedOptions().maximumFractionDigits ?? 2
}

/** 13200 JPY → "13200"; 123450 CNY → "1234.50"; -5 CNY → "-0.05". Exact, no floats. */
export function minorToDecimalString(amount: number, currency: string): string {
  if (!Number.isSafeInteger(amount)) throw new RangeError('money amount must be a safe integer')
  const digits = currencyDecimals(currency)
  const sign = amount < 0 ? '-' : ''
  const abs = String(Math.abs(amount))
  if (digits === 0) return sign + abs
  const padded = abs.padStart(digits + 1, '0')
  return `${sign}${padded.slice(0, -digits)}.${padded.slice(-digits)}`
}

type IntlStringFormat = (value: `${number}`) => string

function fmt(amount: number, currency: string, signDisplay: 'auto' | 'exceptZero'): string {
  const decimal = minorToDecimalString(amount, currency) as `${number}`
  return (formatter(currency, signDisplay).format as IntlStringFormat)(decimal)
}

/** {amount: 13200, currency: 'JPY'} → "JP¥13,200" */
export function formatMoney(money: Money): string {
  return fmt(money.amount, money.currency, 'auto')
}

/** Always shows the sign: "+¥12.00" / "-¥12.00" / "¥0.00". Use with 应收/应付 text, never alone. */
export function formatSignedMoney(money: Money): string {
  return fmt(money.amount, money.currency, 'exceptZero')
}

/** "JP¥210,000–250,000", or a single figure when min === max. */
export function formatMoneyRange(range: MoneyRange): string {
  if (range.min === range.max) return formatMoney({ amount: range.min, currency: range.currency })
  const low = formatMoney({ amount: range.min, currency: range.currency })
  const digits = currencyDecimals(range.currency)
  const plain = new Intl.NumberFormat(LOCALE, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  const high = (plain.format as IntlStringFormat)(minorToDecimalString(range.max, range.currency) as `${number}`)
  return `${low}–${high}`
}
