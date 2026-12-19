import type { Currency, Money, Rate } from '@/api/types'
import { divRound, parseDecimal, toSafeNumber, unitScale } from './decimal'

/** The agreed rates by currency: how much settle currency one unit is worth. */
export type RateMap = ReadonlyMap<Currency, string>

export function rateMap(rates: readonly Pick<Rate, 'currency' | 'rate'>[]): RateMap {
  return new Map(rates.map((r) => [r.currency, r.rate]))
}

/**
 * Convert `money` into `settle` with the agreed rate, rounded half away from
 * zero to the settle currency's minor unit (architecture.md §4.7). Same
 * currency: unchanged. No usable rate: null — callers must say so rather than
 * show a wrong number.
 */
export function convert(money: Money, settle: Currency, rates: RateMap): Money | null {
  if (money.currency === settle) return { amount: money.amount, currency: settle }
  const text = rates.get(money.currency)
  const rate = text === undefined ? null : parseDecimal(text)
  if (!rate || rate.num === 0n) return null
  // amount / 10^from × rate × 10^to, exactly, then rounded once.
  const num = BigInt(money.amount) * rate.num * unitScale(settle)
  const den = rate.den * unitScale(money.currency)
  return { amount: toSafeNumber(divRound(num, den)), currency: settle }
}

/** What an expense cost in the settle currency before any refund: `charged` wins over the rate. */
export function convertedTotal(
  e: { amount: Money; charged: Money | null },
  settle: Currency,
  rates: RateMap,
): Money | null {
  if (e.charged && e.charged.currency === settle) return e.charged
  return convert(e.amount, settle, rates)
}
