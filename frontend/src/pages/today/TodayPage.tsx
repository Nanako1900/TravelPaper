import { useBook } from '@/api/books'
import { routes } from '@/app/paths'
import { ButtonLink, ErrorState } from '@/components/ui'
import { copy } from '@/copy'
import { BookCover } from '@/features/photos'
import { useBookId } from '@/layouts/useBookId'
import { CompareCard } from './CompareCard'
import { Countdown } from './Countdown'
import { DepartureDay } from './DepartureDay'
import { InboxCard } from './InboxCard'
import { MyBookings } from './MyBookings'
import { TodayHeader } from './TodayHeader'
import { TodaySkeleton } from './TodaySkeleton'

/** /b/:bookId 今天. Built for the before-departure phase (prototype Main.dc.html). */
export function TodayPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)

  if (overview.isPending) return <TodaySkeleton />
  if (overview.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      </div>
    )
  }

  const { book, members, days, counts } = overview.data
  const people = members.filter((m) => m.status === 'active').length

  return (
    <>
      <TodayHeader book={book} members={members} />
      <BookCover book={book} className="px-page pt-3" />
      {book.phase === 'before' ? (
        <>
          <Countdown book={book} days={days} people={people} />
          <InboxCard bookId={book.id} count={counts.inbox} />
          <CompareCard book={book} />
          <MyBookings book={book} members={members} total={counts.bookings_total} />
          <DepartureDay book={book} />
        </>
      ) : (
        <div className="flex flex-col gap-3 px-page pt-6">
          <p className="m-0 text-body text-ink-2">{copy.today.otherPhase}</p>
          <ButtonLink to={routes.itinerary(book.id)} variant="link">
            {copy.nav.itinerary}
          </ButtonLink>
        </div>
      )}
    </>
  )
}
