import { Navigate, useMatch, useNavigate, useParams } from 'react-router'
import { useBook, useNamedMembers } from '@/api/books'
import { patterns, routes } from '@/app/paths'
import { Button, ErrorState, PageHeader } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { DayView } from './DayView'
import { ItemDetailPage } from './ItemDetailPage'
import { ItinerarySkeleton } from '@/features/itinerary/ItinerarySkeleton'
import { useWideScreen } from './useWideScreen'

/**
 * /b/:bookId/days/:date 行程 (ui.md §1, product design §5.1, §5.8) and
 * /b/:bookId/days/:date/items/:itemId, one item's detail (README "Item detail").
 * Phones: one column; an item's detail is a page of its own, its editor a
 * bottom sheet over it. ≥ 1024px: two columns, the open item's detail (or
 * editor) on the right (ui.md §2); the route's `layout: 'wide'` handle widens
 * the shell for it.
 */
export function ItineraryPage() {
  const bookId = useBookId()
  const { date = '' } = useParams<{ date: string }>()
  const navigate = useNavigate()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const wide = useWideScreen()
  const itemId = useMatch(patterns.item)?.params.itemId ?? null

  if (overview.isPending) return <ItinerarySkeleton withHeader />
  if (overview.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={overview.error} onRetry={() => overview.refetch()} />
      </div>
    )
  }

  const { book, days } = overview.data
  const dates = days.map((d) => d.date)
  // A date outside the trip: go to the default day.
  if (!dates.includes(date)) return <Navigate to={routes.itinerary(bookId)} replace />
  if (itemId && !wide)
    return <ItemDetailPage key={itemId} book={book} members={members} dates={dates} date={date} itemId={itemId} />

  return (
    <div className="flex flex-col">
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
      <DayView
        key={date}
        book={book}
        members={members}
        dates={dates}
        date={date}
        summary={days.find((d) => d.date === date)}
        wide={wide}
        itemId={itemId}
      />
    </div>
  )
}
