/**
 * Deep equality for JSON-shaped values (what the API sends and the forms
 * build). Object key order does not matter — the backend renders maps in its
 * own order, so `JSON.stringify` would see changes that are not there.
 */
export function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false
  if (Array.isArray(a) !== Array.isArray(b)) return false
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((x, i) => sameValue(x, b[i]))
  const x = a as Record<string, unknown>
  const y = b as Record<string, unknown>
  // A missing key and `undefined` are the same thing in JSON.
  const keys = new Set([...Object.keys(x), ...Object.keys(y)])
  for (const k of keys) if (!sameValue(x[k], y[k])) return false
  return true
}

/** Do `a` and `b` agree on each of `keys`? */
export const sameFields = <T>(a: T, b: T, keys: readonly (keyof T)[]): boolean =>
  keys.every((k) => sameValue(a[k] ?? null, b[k] ?? null))
