/**
 * The one source of "now" for the app and the mock backend. Pages never call
 * `new Date()` to decide what today is: they go through `todayIn` / `clockIn`
 * (lib/time.ts), which read this. Tests pin it with `setNow` (see
 * src/test/today.ts) so every phase of a trip can be rendered on purpose.
 */
let fixed: number | null = null

export function now(): Date {
  return fixed === null ? new Date() : new Date(fixed)
}

/** Pin the clock (tests only). `null` goes back to the real time. */
export function setNow(at: Date | null): void {
  fixed = at === null ? null : at.getTime()
}
