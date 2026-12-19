/** Deterministic UUID-v7-shaped ids so fixtures and tests can refer to them by name. */
export function uuid(n: number): string {
  return `0195f000-0000-7000-8000-${n.toString(16).padStart(12, '0')}`
}

let next = 0x10000

/** A fresh id for entities created at runtime. */
export function newId(): string {
  next += 1
  return uuid(next)
}

export function resetIds(): void {
  next = 0x10000
}
