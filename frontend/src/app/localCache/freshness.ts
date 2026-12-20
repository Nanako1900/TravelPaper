import type { Query } from '@tanstack/react-query'
import { copy } from '@/copy'

/** When this page load started: anything older on screen came from the copy on this device. */
export const SESSION_START = Date.now()

export type Freshness = { kind: 'refreshing' | 'offline'; since: number } | null

/**
 * Whether what is on screen is last time's copy: some query a page is
 * showing holds data from before this launch, and it is being fetched again
 * (`refreshing`) or that did not get through (`offline`: failed, waiting to
 * try again, or paused because the device is offline). `since` is the oldest such answer.
 */
export function freshnessOf(queries: Query[], sessionStart = SESSION_START): Freshness {
  let since = Infinity
  let refreshing = false
  let offline = false
  for (const q of queries) {
    const { status, dataUpdatedAt, fetchStatus, error, fetchFailureCount } = q.state
    // A query that never had an answer (e.g. a 404 for a book I left) shows nothing old: its error page is all there is.
    if (q.getObserversCount() === 0 || status === 'pending' || dataUpdatedAt === 0 || dataUpdatedAt >= sessionStart)
      continue
    since = Math.min(since, dataUpdatedAt)
    // Still fetching after a try got no answer: waiting to try again (app/queryClient `retry`).
    if (fetchStatus === 'fetching' && fetchFailureCount === 0) refreshing = true
    else if (fetchStatus !== 'idle' || error) offline = true
  }
  if (since === Infinity) return null
  if (refreshing) return { kind: 'refreshing', since }
  return offline ? { kind: 'offline', since } : null
}

/** "刚才" / " 5 分钟前" / " 3 小时前" / " 2 天前". */
export function ageText(since: number, now = Date.now()): string {
  const t = copy.ui.freshness
  const minutes = Math.floor((now - since) / 60_000)
  if (minutes < 1) return t.justNow
  if (minutes < 60) return t.minutes(minutes)
  const hours = Math.floor(minutes / 60)
  return hours < 24 ? t.hours(hours) : t.days(Math.floor(hours / 24))
}
