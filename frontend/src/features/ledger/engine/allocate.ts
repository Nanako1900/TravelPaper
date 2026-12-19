import { toSafeNumber } from './decimal'

/**
 * Split `total` minor units in proportion to `weights` (same order as the
 * members, i.e. by join order). Each part is rounded down; the units left
 * over go one each to the parts with a weight, in that order, from the first
 * (architecture.md §4.7). The parts always add up to `total`, and the same
 * input always gives the same parts. A negative total is split as its
 * magnitude and negated.
 */
export function allocate(total: number, weights: readonly number[]): number[] {
  if (total < 0) return allocate(-total, weights).map((n) => (n === 0 ? 0 : -n))
  const w = weights.map((x) => BigInt(Math.max(0, Math.trunc(x))))
  const sum = w.reduce((a, b) => a + b, 0n)
  if (sum === 0n) return weights.map(() => 0)
  const t = BigInt(total)
  const parts = w.map((x) => (t * x) / sum)
  let left = t - parts.reduce((a, b) => a + b, 0n)
  for (let i = 0; left > 0n; i = (i + 1) % parts.length) {
    if ((w[i] ?? 0n) > 0n) {
      parts[i] = (parts[i] ?? 0n) + 1n
      left -= 1n
    }
  }
  return parts.map(toSafeNumber)
}
