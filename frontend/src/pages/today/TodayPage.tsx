import { lazy, Suspense } from 'react'
import { useAttention } from '@/api/attention'
import { useBook, useNamedMembers } from '@/api/books'
import { ErrorState } from '@/components/ui'
import { useBookId } from '@/layouts/useBookId'
import { firstLoad } from '@/lib/firstLoad'
import { bookToday } from '@/lib/phase'
import { AfterTrip } from './LazyAfterTrip'
import { AttentionCard } from './AttentionCard'
import { CompareCard } from './CompareCard'
import { Countdown } from './Countdown'
import { DepartureDay } from './DepartureDay'
import { InboxCard } from './InboxCard'
import { MyBookings } from './MyBookings'
import { OnTheRoad } from './OnTheRoad'
import { TaxRefundPin } from './TaxRefundPin'
import { TodayHeader } from './TodayHeader'
import { CoverPlaceholder, TodaySkeleton } from './TodaySkeleton'

// The cover and its upload sheet load after the page itself (they pull in the attachment code).
const BookCover = lazy(() => import('@/features/photos').then((m) => ({ default: m.BookCover })))

/**
 * /b/:bookId 今天. What it shows follows the three phases of a trip (product
 * design §2), by the date at the destination: 出发前, 路上, 回来后. Reminders
 * for this book sit near the top in every phase; on the departure day and
 * the day before, "出境前先办退税" is pinned.
 */
export function TodayPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  // 和你有关 sits near the top: wait for it with the page (BookLayout asks for it as early as the overview).
  const attention = useAttention()

  if (overview.isPending || firstLoad(attention)) return <TodaySkeleton />
  if (overview.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={overview.error} onRetry={() => overview.refetch()} />
      </div>
    )
  }

  const { book, days, counts } = overview.data
  const people = members.filter((m) => m.status === 'active').length
  const { today, phase } = bookToday(book)

  return (
    <>
      <TodayHeader book={book} members={members} />
      <Suspense fallback={<CoverPlaceholder book={book} />}>
        <BookCover book={book} className="px-page pt-3" />
      </Suspense>
      {phase === 'before' && (
        <>
          <Countdown book={book} days={days} people={people} />
          <AttentionCard book={book} members={members} withoutInbox />
          <InboxCard bookId={book.id} count={counts.inbox} />
          <CompareCard book={book} />
          <MyBookings book={book} members={members} total={counts.bookings_total} />
          <DepartureDay book={book} />
        </>
      )}
      {phase === 'during' && (
        <>
          <OnTheRoad
            book={book}
            today={today}
            days={days}
            top={
              <>
                <TaxRefundPin book={book} members={members} today={today} />
                <AttentionCard book={book} members={members} withoutInbox />
                <InboxCard bookId={book.id} count={counts.inbox} />
              </>
            }
          />
        </>
      )}
      {phase === 'after' && (
        <>
          <AfterTrip book={book} members={members} today={today} />
          <AttentionCard book={book} members={members} />
        </>
      )}
    </>
  )
}
