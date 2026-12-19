import { putBookingInCache, useBookingAction } from '@/api/bookings'
import { useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import type { Booking, Item, Member, Transport } from '@/api/types'
import { Button, Money, StatusTag, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { formatClock, formatMonthDay } from '@/lib/time'
import { bookingSite } from './bookingSites'
import { useQueryClient } from '@tanstack/react-query'

const t = copy.route.ticket

interface Props {
  bookId: string
  item: Item & { transport: Transport }
  booking: Booking | undefined
  me: string
  members: Member[]
  readOnly: boolean
}

function statusTag(booking: Booking | undefined, item: Item) {
  if (booking?.status === 'booked') return <StatusTag tone="done">{t.status.booked}</StatusTag>
  if (booking?.status === 'dropped') return <StatusTag tone="neutral">{t.status.dropped}</StatusTag>
  if (booking || item.needs_booking) return <StatusTag tone="attention">{t.status.todo}</StatusTag>
  return null
}

function ownerLine(booking: Booking | undefined, me: string, members: Member[]): string | null {
  if (!booking || booking.status !== 'todo') return null
  const id = booking.assignee_member_id
  if (!id) return t.unclaimed
  return t.by(id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? ''))
}

/** 长途票 (product design §5.6): route, service, times, people, fare, status, "去订票", "标为已订". */
export function TransportCard({ bookId, item, booking, me, members, readOnly }: Props) {
  const qc = useQueryClient()
  const tr = item.transport
  const toast = useUndoToast()
  const action = useBookingAction(bookId)
  const revert = useRevertChangeSet(bookId)
  const site = bookingSite(tr.booking_rule)
  const owner = ownerLine(booking, me, members)
  const times = t.times(tr.depart_time && formatClock(tr.depart_time), tr.arrive_time && formatClock(tr.arrive_time))

  const markBooked = (b: Booking) =>
    action.mutate(
      { booking: b, action: 'mark-booked' },
      {
        onSuccess: ({ changeSetId }) =>
          toast.show({
            message: t.bookedToast,
            onUndo: changeSetId
              ? () =>
                  revert.mutate(changeSetId, {
                    onSuccess: () => toast.show({ message: t.undone }),
                    onError: (err) => toast.show({ message: errorText(err) }),
                  })
              : undefined,
          }),
        onError: (err) => {
          // Someone else just changed this booking: show theirs, they can try again.
          const current = isApiError(err) ? (err.details.current as Booking | undefined) : undefined
          if (isConflict(err) && current) putBookingInCache(qc, bookId, current)
          toast.show({ message: errorText(err) })
        },
      },
    )

  return (
    <div className="flex flex-col gap-2 rounded-control border border-line-strong p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col">
          <span className="text-label text-ink-3">{t.label}</span>
          <span className="text-body font-semibold">{t.route(tr.from, tr.to)}</span>
          <span className="text-secondary text-ink-2">{t.service(tr.service, tr.number)}</span>
        </div>
        {statusTag(booking, item)}
      </div>
      <p className="m-0 flex flex-wrap gap-x-2 text-secondary text-ink-2">
        {times && <span className="tabular">{times}</span>}
        <span>{t.pax(tr.pax)}</span>
        {tr.seat_class && <span>{tr.seat_class}</span>}
        {tr.fare && (
          <span>
            {t.farePerPerson} <Money value={tr.fare} />
          </span>
        )}
      </p>
      {owner && <p className="m-0 text-label text-ink-3">{owner}</p>}
      {tr.reservation_no && <p className="m-0 text-label text-ink-3">{t.reservation(tr.reservation_no)}</p>}
      {tr.seats && <p className="m-0 text-label text-ink-3">{t.seats(tr.seats)}</p>}
      {site && booking?.status !== 'booked' && (
        <p className="m-0 text-label text-ink-3">
          {t.fillIn(formatMonthDay(item.date), tr.from, tr.to, tr.pax, tr.seat_class)}
        </p>
      )}
      {!readOnly && (site || booking?.status === 'todo') && (
        <div className="flex flex-wrap gap-2">
          {site && booking?.status !== 'booked' && (
            <a
              href={site.url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex min-h-target items-center rounded-control border border-accent px-3.5 text-[14px] font-semibold"
            >
              {t.book(site.name)}
            </a>
          )}
          {booking?.status === 'todo' && (
            <Button disabled={action.isPending} onClick={() => markBooked(booking)}>
              {t.markBooked}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
