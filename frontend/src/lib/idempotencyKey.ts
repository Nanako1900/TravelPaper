/** A fresh `Idempotency-Key` (openapi: 1–128 printable ASCII characters). */
export function newIdempotencyKey(): string {
  const c = globalThis.crypto
  if (typeof c?.randomUUID === 'function') return `exp-${c.randomUUID()}`
  const bytes = new Uint8Array(16)
  c.getRandomValues(bytes)
  return `exp-${[...bytes].map((b) => b.toString(16).padStart(2, '0')).join('')}`
}
