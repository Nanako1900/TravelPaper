import type { Money } from '@/api/types'
import { currencyDecimals, minorToDecimalString } from '@/lib/money'

/**
 * "36,000" JPY → 36000; "128.5" CNY → 12850. Exact string arithmetic, no floats.
 * Returns null when the text is not an amount with at most the currency's
 * number of decimals. Empty text is handled by the caller.
 */
export function parseAmount(text: string, currency: string): number | null {
  const clean = text.replace(/[,\s，]/g, '')
  const digits = currencyDecimals(currency)
  const pattern = digits === 0 ? /^\d+$/ : new RegExp(`^\\d+(\\.\\d{1,${digits}})?$`)
  if (!pattern.test(clean)) return null
  const [whole = '0', frac = ''] = clean.split('.')
  const minor = Number(whole + frac.padEnd(digits, '0'))
  return Number.isSafeInteger(minor) ? minor : null
}

/** The other way round, for prefilling an input. */
export function amountText(money: Money | null): string {
  return money ? minorToDecimalString(money.amount, money.currency) : ''
}
