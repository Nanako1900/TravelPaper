import { Navigate, Outlet, useLocation } from 'react-router'
import { useBook } from '@/api/books'
import { routes } from '@/app/paths'
import { Banner, BottomNav } from '@/components/ui'
import { copy } from '@/copy'
import { isNoAccess } from '@/lib/errors'
import { useBookId } from './useBookId'

/**
 * Shell of every /b/:bookId page: loads the overview once (pages read the same
 * cached query with `useBook`), sends unknown books and no-access back to
 * 我的旅书, shows the archived banner, and draws the bottom navigation.
 * Pages render their own loading / error states.
 */
export function BookLayout() {
  const bookId = useBookId()
  const { pathname } = useLocation()
  const { data, error } = useBook(bookId)

  if (error && isNoAccess(error)) return <Navigate to={routes.home()} replace />

  return (
    <div className="flex min-h-dvh flex-1 flex-col">
      {data?.book.archived && <Banner>{copy.common.archivedBanner}</Banner>}
      <main className="flex flex-1 flex-col pb-7">
        <Outlet />
      </main>
      <BottomNav bookId={bookId} pathname={pathname} />
    </div>
  )
}
