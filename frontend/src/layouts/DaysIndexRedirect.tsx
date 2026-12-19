import { Navigate } from 'react-router'
import { useBook } from '@/api/books'
import { routes } from '@/app/paths'
import { LoadingRegion, Skeleton } from '@/components/ui'
import { todayIn } from '@/lib/time'
import { useBookId } from './useBookId'

/** /b/:bookId/days → today's date during the trip, otherwise the first day. */
export function DaysIndexRedirect() {
  const bookId = useBookId()
  const { data } = useBook(bookId)
  if (!data) {
    return (
      <LoadingRegion>
        <Skeleton className="mx-page mt-6 h-16" />
      </LoadingRegion>
    )
  }
  const { book } = data
  const today = todayIn(book.timezone)
  const date = book.phase === 'during' ? today : book.start_date
  return <Navigate to={routes.day(bookId, date)} replace />
}
