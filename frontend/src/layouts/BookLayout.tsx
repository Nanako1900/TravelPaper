import { lazy, Suspense, type ReactNode } from 'react'
import { Navigate, Outlet, useLocation } from 'react-router'
import { useBook, useNamedMembers } from '@/api/books'
import { routes } from '@/app/paths'
import { Banner, BottomNav } from '@/components/ui'
import { copy } from '@/copy'
import { isApiError } from '@/api/errors'
import { isNoAccess } from '@/lib/errors'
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
 * Pages render their own loading / error states.
 */
export function BookLayout({ notFound }: { notFound?: ReactNode }) {
  const bookId = useBookId()
  const { pathname } = useLocation()
  const { data, error } = useBook(bookId)
  const members = useNamedMembers(bookId, data?.members)

  // An unknown book (or one we may not know about) gets the not-found page; logged out goes to the login entry.
  if (notFound && isApiError(error) && (error.code === 'not_found' || error.code === 'forbidden')) return notFound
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
      <BottomNav bookId={bookId} pathname={pathname} />
    </div>
  )
}
