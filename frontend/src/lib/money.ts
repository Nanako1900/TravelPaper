import type { Book, Money, MoneyRange } from '@/api/types'

/**
 * Money formatting and parsing. Amounts are integers in the currency's minor
 * unit (data-model.md "Money"). We never go through a float: the integer is
 * turned into an exact decimal string and handed to Intl, which accepts
 * strings, and typed text is turned back into an integer digit by digit.
 *
 * Symbols (ui.md §6 金额): within one book, when only one of JPY and CNY is
 * among its local and settle currencies, that one is written `¥`; when both
 * are, JPY is `JP¥` and CNY is `CN¥`. Every other currency keeps the zh-CN
 * symbol (`US$`, `£`, `€` …). So pages pass the book, never a symbol.
 */

const LOCALE = 'zh-CN'
const formatters = new Map<string, Intl.NumberFormat>()

/** The two currencies of a book that decide how yen and yuan are written. */
export type MoneyBook = Pick<Book, 'local_currency' | 'settle_currency'>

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

/**
 * What a person typed → minor units, exactly: "36,000" JPY → 36000,
 * "128.5" CNY → 12850, "1.001" KWD → 1001. Thousands separators (`,` `，`)
 * and spaces are ignored. Returns null for anything else: empty text, a
 * sign, letters, more decimals than the currency has, or a number too large
 * to hold exactly. Callers decide whether empty text means "no amount".
 */
export function parseMoney(text: string, currency: string): number | null {
  const m = /^(\d+)(?:\.(\d+))?$/.exec(text.replace(/[,，\s]/g, ''))
  if (!m) return null
  const whole = m[1] ?? ''
  const frac = m[2] ?? ''
  const digits = currencyDecimals(currency)
  if (frac.length > digits) return null
  const minor = Number(whole + frac.padEnd(digits, '0'))
  return Number.isSafeInteger(minor) ? minor : null
}

/** The other way round, for prefilling an input: 12850 CNY → "128.50"; null → "". */
export function moneyInputText(money: Money | null): string {
  return money ? minorToDecimalString(money.amount, money.currency) : ''
}

const YEN = new Set(['JPY', 'CNY'])

/** `¥`, `JP¥` or `CN¥` for yen and yuan in this book; null = Intl's own symbol. */
export function currencySymbol(currency: string, book: MoneyBook): string | null {
  if (!YEN.has(currency)) return null
  const other = currency === 'JPY' ? 'CNY' : 'JPY'
  const otherInBook = book.local_currency === other || book.settle_currency === other
  if (!otherInBook) return '¥'
  return currency === 'JPY' ? 'JP¥' : 'CN¥'
}

type IntlStringParts = (value: `${number}`) => Intl.NumberFormatPart[]

function fmt(amount: number, currency: string, book: MoneyBook, signDisplay: 'auto' | 'exceptZero'): string {
  const decimal = minorToDecimalString(amount, currency) as `${number}`
  const parts = (formatter(currency, signDisplay).formatToParts as IntlStringParts)(decimal)
  const symbol = currencySymbol(currency, book)
  return parts.map((p) => (p.type === 'currency' && symbol !== null ? symbol : p.value)).join('')
}

/** {amount: 13200, currency: 'JPY'} → "¥13,200" in a JPY/JPY book, "JP¥13,200" in a JPY/CNY book. */
export function formatMoney(money: Money, book: MoneyBook): string {
  return fmt(money.amount, money.currency, book, 'auto')
}

/** Always shows the sign: "+¥12.00" / "-¥12.00" / "¥0.00". Use with 应收/应付 text, never alone. */
export function formatSignedMoney(money: Money, book: MoneyBook): string {
  return fmt(money.amount, money.currency, book, 'exceptZero')
}

type IntlStringFormat = (value: `${number}`) => string

/** "¥210,000–250,000", or a single figure when min === max. */
export function formatMoneyRange(range: MoneyRange, book: MoneyBook): string {
  const low = formatMoney({ amount: range.min, currency: range.currency }, book)
  if (range.min === range.max) return low
  const digits = currencyDecimals(range.currency)
  const plain = new Intl.NumberFormat(LOCALE, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  const high = (plain.format as IntlStringFormat)(minorToDecimalString(range.max, range.currency) as `${number}`)
  return `${low}–${high}`
}
