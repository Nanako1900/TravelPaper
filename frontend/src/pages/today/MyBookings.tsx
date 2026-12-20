import { Link } from 'react-router'
import { useBookings } from '@/api/bookings'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { ErrorState, SectionHeading, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { BookingRow } from './BookingRow'
import { myTurn } from './myTurn'
import { useBookingRowActions } from '@/features/bookings/useBookingRowActions'

const t = copy.today.bookings

/** 轮到你订的: claim / mark booked, each with an undo toast and conflict handling. */
export function MyBookings({ book, members, total }: { book: Book; members: Member[]; total: number }) {
  const bookings = useBookings(book.id)
  const actions = useBookingRowActions(book.id)
  const rows = bookings.data ? myTurn(bookings.data.items, book.me, actions.touched) : []
  const left = rows.filter((b) => b.status === 'todo').length

  return (
    <section aria-labelledby="bookings-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="bookings-h" aside={bookings.data && t.left(left)}>
        {t.heading}
      </SectionHeading>
      {bookings.isPending && <Skeleton className="h-[148px]" />}
      {bookings.isError && <ErrorState error={bookings.error} onRetry={() => bookings.refetch()} />}
      {bookings.data && rows.length === 0 && (
        <p className="m-0 rounded-card border border-line bg-surface p-card text-[14px] text-ink-2">{t.none}</p>
      )}
      {rows.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {rows.map((b) => (
            <BookingRow
              key={b.id}
              booking={b}
              me={book.me}
              members={members}
              readOnly={book.archived}
              busy={actions.pending.has(b.id)}
              pendingKind={actions.pending.get(b.id)}
              conflict={actions.conflict?.bookingId === b.id ? actions.conflict : null}
              onAction={actions.run}
              onUseTheirs={actions.useTheirs}
              onUseMine={actions.useMine}
            />
          ))}
        </ul>
      )}
      <Link to={routes.bookings(book.id)} className="flex min-h-target items-center text-[14px] font-medium">
        {t.seeAll(total)}
      </Link>
    </section>
  )
}
