import type { QueryClient } from '@tanstack/react-query'
import { matchPath } from 'react-router'
import type { BookOverview } from '@/api/types'
import { todayIn } from '@/lib/time'
import { pageModules, type PageName } from './pageModules'
import { patterns } from './paths'

/**
 * Warming pages before they are opened (README "Moving between pages"):
 *  - in a book, when the browser is idle: the code and first-screen data of
 *    the five tabs (`prefetchBookTabs`);
 *  - any in-app link, the moment it is pressed: that page's code and data
 *    (`prefetchPath`, wired in RootLayout).
 * Data is only fetched when it is not already fresh in the cache. On a slow
 * link or with Save-Data, nothing is fetched while idle and a press warms the
 * code only.
 */

interface NetworkInformation {
  saveData?: boolean
  effectiveType?: string
}

/** Save-Data or a 2G-class link. iOS Safari does not tell; there it is always false. */
export function isConstrained(): boolean {
  const c = (navigator as Navigator & { connection?: NetworkInformation }).connection
  return Boolean(c?.saveData || (c?.effectiveType && /(^|-)2g$/.test(c.effectiveType)))
}

const warmCode = (name: PageName) => void pageModules[name]().catch(() => undefined)

/** Run a data prefetcher once its (small, separate) chunk is here. */
const warmData = (pattern: string, client: QueryClient, params: Record<string, string | undefined>) =>
  void import('./prefetchData').then((m) => m.DATA[pattern]?.(client, params)).catch(() => undefined)

const CODE: Partial<Record<string, PageName>> = {
  [patterns.newBook]: 'newBook',
  [patterns.connectAi]: 'connectAi',
  [patterns.day]: 'itinerary',
  [patterns.item]: 'itinerary',
  [patterns.route]: 'route',
  [patterns.bookings]: 'bookings',
  [patterns.activity]: 'activity',
  [patterns.ledger]: 'ledger',
  [patterns.taxRefunds]: 'taxRefunds',
  [patterns.history]: 'history',
  [patterns.inbox]: 'inbox',
  [patterns.reader]: 'reader',
  [patterns.bookPages]: 'bookPages',
  [patterns.journal]: 'journal',
  [patterns.shareSettings]: 'shareSettings',
  [patterns.settings]: 'settings',
  [patterns.album]: 'album',
}

/** The routes prefetchData.ts has data for (kept in step by prefetch.test.ts). */
export const DATA_PATTERNS: readonly string[] = [
  patterns.home,
  patterns.book,
  patterns.day,
  patterns.item,
  patterns.route,
  patterns.bookings,
  patterns.ledger,
  patterns.taxRefunds,
  patterns.reader,
  patterns.album,
  patterns.bookPages,
  patterns.journal,
]

/** Every route a press can warm (code, data or both). */
const PATTERNS = [...new Set([...Object.keys(CODE), ...DATA_PATTERNS])]

/** Warm the page at `pathname` (an in-app path, no origin). Unknown paths are ignored. */
export function prefetchPath(client: QueryClient, pathname: string): void {
  const constrained = isConstrained()
  for (const pattern of PATTERNS) {
    const m = matchPath(pattern, pathname)
    if (!m) continue
    const code = CODE[pattern]
    if (code) warmCode(code)
    if (!constrained) warmData(pattern, client, m.params)
    return
  }
}

/** The five tabs of a book, warmed while the browser has nothing else to do. */
export function prefetchBookTabs(client: QueryClient, overview: BookOverview): () => void {
  if (isConstrained()) return () => undefined
  const { book: b } = overview
  const today = todayIn(b.timezone)
  // The same day /days opens on (DaysIndexRedirect).
  const date = b.phase === 'during' ? today : b.start_date
  let stopWarm: (() => void) | undefined
  let left = false
  const run = () => {
    warmCode('itinerary')
    warmCode('ledger')
    warmCode('album')
    warmCode('reader')
    warmData(patterns.day, client, { bookId: b.id, date })
    warmData(patterns.ledger, client, { bookId: b.id })
    warmData(patterns.album, client, { bookId: b.id })
    warmData(patterns.reader, client, { bookId: b.id })
    // Then, quietly, the rest of the book, so it opens without a network (README "Offline").
    void import('./warmBook')
      .then((m) => {
        if (!left) stopWarm = m.warmBook(client, overview)
      })
      .catch(() => undefined)
  }
  const leave = () => {
    left = true
    stopWarm?.()
  }
  const w = window as Window & {
    requestIdleCallback?: (cb: () => void, o?: { timeout: number }) => number
    cancelIdleCallback?: (id: number) => void
  }
  if (w.requestIdleCallback) {
    const id = w.requestIdleCallback(run, { timeout: 3000 })
    return () => {
      w.cancelIdleCallback?.(id)
      leave()
    }
  }
  // Safari has no requestIdleCallback: wait for the first screen to settle.
  const id = window.setTimeout(run, 1200)
  return () => {
    window.clearTimeout(id)
    leave()
  }
}
