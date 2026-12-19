import { Navigate, useNavigate, useParams } from 'react-router'
import { useBook } from '@/api/books'
import { routes } from '@/app/paths'
import { Button, ErrorState, PageHeader } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { cn } from '@/lib/cn'
import { DayView } from './DayView'
import { ItinerarySkeleton } from './ItinerarySkeleton'
import { useWideScreen } from './useWideScreen'

/**
 * /b/:bookId/days/:date 行程 (ui.md §1, product design §5.1, §5.8).
 * Phones: one column, items open a bottom sheet. ≥ 1024px: two columns, the
 * selected item's editor on the right (ui.md §2).
 */
export function ItineraryPage() {
  const bookId = useBookId()
  const { date = '' } = useParams<{ date: string }>()
  const navigate = useNavigate()
  const overview = useBook(bookId)
  const wide = useWideScreen()

  if (overview.isPending) return <ItinerarySkeleton />
  if (overview.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      </div>
    )
  }

  const { book, members, days } = overview.data
  const dates = days.map((d) => d.date)
  // A date outside the trip: go to the default day.
  if (!dates.includes(date)) return <Navigate to={routes.itinerary(bookId)} replace />

  return (
    <div className={cn('flex flex-col', wide && 'w-[min(1040px,calc(100vw-48px))] self-center')}>
      <PageHeader
        eyebrow={book.title}
        title={copy.itinerary.title}
        action={
          !book.archived && (
            <Button pill variant="accent-outline" onClick={() => navigate({ search: '?item=new' }, { replace: true })}>
              {copy.itinerary.addItem}
            </Button>
          )
        }
      />
      <DayView key={date} book={book} members={members} dates={dates} date={date} wide={wide} />
    </div>
  )
}
