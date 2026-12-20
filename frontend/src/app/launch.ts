import type { QueryClient } from '@tanstack/react-query'
import { keys } from '@/api/keys'
import { fetchMe } from '@/api/me'
import { forgetLastBook, lastBook } from '@/lib/lastBook'
import { isStandalone } from '@/lib/standalone'
import { createLocalCache } from './localCache/localCache'
import { idbStore } from './localCache/store'
import { routes } from './paths'

/** Waiting longer than this for the stored copy is worse than starting without it. */
const RESTORE_TIMEOUT_MS = 600

/**
 * Before the first render: put last launch's answers into the client (when
 * storage answers quickly) and start keeping them.
 */
export async function prepareLocalCache(client: QueryClient): Promise<void> {
  const cache = createLocalCache({ client, store: idbStore(), buster: __CACHE_FORMAT__, onForget: forgetLastBook })
  await cache.restore(RESTORE_TIMEOUT_MS)
  cache.start()
}

/** Ask the server who is logged in now; if that is someone else, the copy is thrown away (localCache.ts). */
export function confirmWhoIsLoggedIn(client: QueryClient): void {
  void client.prefetchQuery({ queryKey: keys.me, queryFn: fetchMe, staleTime: 0 })
}

/**
 * Opened from the home-screen icon (a fresh start at `/`): go straight to the
 * book used last, on its 今天. If that book is gone, BookLayout sends you back
 * to the list and forgets it. A browser tab at `/` shows the list as before.
 */
export function resumeLastBook(): void {
  const { pathname, search, hash } = window.location
  const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0
  if (pathname !== routes.home() || search || hash || idx > 0 || !isStandalone()) return
  const bookId = lastBook()
  if (bookId) window.history.replaceState(null, '', routes.today(bookId))
}
