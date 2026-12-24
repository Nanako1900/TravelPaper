/**
 * What an expense is being recorded from right now. Until the answer the sheet can be closed and opened
 * again on the same thing, on any page; recording it again then would record it twice.
 */
export interface Source {
  key: string
  /**
   * Good for one expense only (an unsent expense, a 待整理 picture): a sheet opened on it before the
   * answer stays refused after it. An itinerary item can have several: only the wait counts.
   */
  once: boolean
}

const sending = new Set<string>()
const recorded = new Map<string, number>()

/** How many expenses were recorded from it; a sheet compares this with what it was when it opened. */
export const timesRecorded = (s: Source | null): number => (s && recorded.get(s.key)) ?? 0

/** Start recording from it. False when it is on its way already, or was recorded since `times`. */
export function startSending(s: Source, times: number): boolean {
  if (sending.has(s.key) || (s.once && timesRecorded(s) !== times)) return false
  sending.add(s.key)
  return true
}

export const sentFrom = (s: Source): void => void recorded.set(s.key, timesRecorded(s) + 1)

export const doneSending = (s: Source): void => void sending.delete(s.key)
