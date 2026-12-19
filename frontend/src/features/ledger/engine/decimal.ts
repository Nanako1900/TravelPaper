import { currencyDecimals } from '@/lib/money'

/**
 * Exact decimal arithmetic for rates and tax rates. A decimal string such as
 * "0.0485" becomes the fraction 485 / 10000 in BigInt, so no amount ever
 * passes through a float (AGENTS.md 红线 8, architecture.md §4.7).
 */
export interface Fraction {
  num: bigint
  den: bigint
}

const DECIMAL = /^(\d+)(?:\.(\d+))?$/

/** "0.0485" → 485/10000. null for anything that is not a plain non-negative decimal. */
export function parseDecimal(text: string): Fraction | null {
  const m = DECIMAL.exec(text.trim())
  if (!m) return null
  const whole = m[1] ?? '0'
  const frac = m[2] ?? ''
  return { num: BigInt(whole + frac), den: 10n ** BigInt(frac.length) }
}

/** A positive decimal (a rate of 0 converts everything to nothing, which is never meant). */
export function isPositiveDecimal(text: string): boolean {
  const f = parseDecimal(text)
  return f !== null && f.num > 0n
}

/** num / den rounded half away from zero (四舍五入). den > 0. */
export function divRound(num: bigint, den: bigint): bigint {
  const neg = num < 0n
  const abs = neg ? -num : num
  const q = (abs * 2n + den) / (den * 2n)
  return neg ? -q : q
}

/** num / den rounded towards zero. den > 0. */
export function divFloor(num: bigint, den: bigint): bigint {
  return num / den
}

/** 10^(digits of currency): how many minor units in one unit. */
export function unitScale(currency: string): bigint {
  return 10n ** BigInt(currencyDecimals(currency))
}

export function toSafeNumber(v: bigint): number {
  const n = Number(v)
  if (!Number.isSafeInteger(n)) throw new RangeError('amount out of range')
  return n
}
