import type { Money } from '@/api/types'
import { divFloor, parseDecimal, toSafeNumber } from './decimal'

/**
 * Japan's consumption tax, from a tax-included price: price × r / (1 + r),
 * rounded down (a shop may deduct a fee, so never promise more). The page
 * shows it as an estimate the person can change (product design §6.8).
 */
export function estimateRefund(taxIncluded: Money, taxRate: string): Money | null {
  const r = parseDecimal(taxRate)
  if (!r) return null
  const num = BigInt(taxIncluded.amount) * r.num
  const den = r.den + r.num
  return { amount: toSafeNumber(divFloor(num, den)), currency: taxIncluded.currency }
}

/** The price without tax: price / (1 + r), rounded down. Used for the ¥5,000 shop-day threshold. */
export function taxExcluded(taxIncluded: Money, taxRate: string): Money | null {
  const r = parseDecimal(taxRate)
  if (!r) return null
  const num = BigInt(taxIncluded.amount) * r.den
  const den = r.den + r.num
  return { amount: toSafeNumber(divFloor(num, den)), currency: taxIncluded.currency }
}
