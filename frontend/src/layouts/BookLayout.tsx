import { useQueryClient } from '@tanstack/react-query'
import { lazy, Suspense, useEffect, type ReactNode } from 'react'
import { Navigate, Outlet, useLocation, useNavigation } from 'react-router'
import { attentionQuery } from '@/api/attention'
import { bookingsQuery } from '@/api/bookings'
import { useBook, useNamedMembers } from '@/api/books'
import { keys } from '@/api/keys'
import type { BookOverview } from '@/api/types'
import { routes } from '@/app/paths'
import { Banner, BottomNav } from '@/components/ui'
import { copy } from '@/copy'
import { isApiError } from '@/api/errors'
import { isNoAccess } from '@/lib/errors'
import { forgetLastBook, lastBook, rememberLastBook } from '@/lib/lastBook'
import { bookToday } from '@/lib/phase'
import { useBookId } from './useBookId'

// Only during the trip, with uploads and the 记一笔 sheet behind it: its own chunk.
const OnTheRoadActions = lazy(() =>
  import('@/features/onTheRoad/OnTheRoadActions').then((m) => ({ default: m.OnTheRoadActions })),
)

/**
 * Shell of every /b/:bookId page: loads the overview once (pages read the same
 * cached query with `useBook`), sends unknown books and no-access back to
 * 我的旅书, shows the archived banner, and draws the bottom navigation.
 * Pages render their own loading / error states. Also remembers the book for
 * the next launch and, once it is on screen, warms the other tabs.
 */
export function BookLayout({ notFound }: { notFound?: ReactNode }) {
  const bookId = useBookId()
  const { pathname } = useLocation()
  // While the next page loads, its tab already lights up.
  const pendingPath = useNavigation().location?.pathname
  const { data, error } = useBook(bookId)
  const members = useNamedMembers(bookId, data?.members)
  const client = useQueryClient()
  const loaded = data !== undefined

  useEffect(() => {
    if (loaded) rememberLastBook(bookId)
  }, [bookId, loaded])
  // Asked for together with the overview, not after it: 今天 shows both, and the bookings list.
  useEffect(() => {
    void client.prefetchQuery(attentionQuery())
    void client.prefetchQuery(bookingsQuery(bookId))
  }, [bookId, client])
  useEffect(() => {
    const overview = client.getQueryData<BookOverview>(keys.book(bookId))
    if (!loaded || !overview) return
    let stop: (() => void) | undefined
    let cancelled = false
    void import('@/app/prefetch')
      .then((m) => {
        if (!cancelled) stop = m.prefetchBookTabs(client, overview)
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
      stop?.()
    }
  }, [bookId, loaded, client])

  const gone = isApiError(error) && (error.code === 'not_found' || error.code === 'forbidden')
  // The book the app reopened is gone or closed to me: back to the list, and do not reopen it again.
  if (gone && lastBook() === bookId) {
    forgetLastBook()
    return <Navigate to={routes.home()} replace />
  }
  // An unknown book (or one we may not know about) gets the not-found page; logged out goes to the login entry.
  if (notFound && gone) return notFound
  if (error && isNoAccess(error)) return <Navigate to={routes.home()} replace />

  const onTheRoad = data && !data.book.archived && bookToday(data.book).phase === 'during'
  return (
    <div className="flex min-h-dvh flex-1 flex-col">
      {data?.book.archived && <Banner>{copy.common.archivedBanner}</Banner>}
      <main className={onTheRoad ? 'flex flex-1 flex-col pb-24' : 'flex flex-1 flex-col pb-7'}>
        <Outlet />
      </main>
      {onTheRoad && (
        <Suspense fallback={null}>
          <OnTheRoadActions book={data.book} members={members} />
        </Suspense>
      )}
      <BottomNav bookId={bookId} pathname={pendingPath ?? pathname} />
    </div>
  )
}
