import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { putBookingInCache, useBookingAction } from '@/api/bookings'
import { useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import type { Book, Booking, Item, Member, Transport } from '@/api/types'
import { Button, ConflictNotice, Money, StatusTag, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { formatClock, formatMonthDay } from '@/lib/time'
import { revertMessage } from '@/features/changes/revertMessage'
import { bookingSite } from './bookingSites'

const t = copy.route.ticket

interface Props {
  book: Book
  item: Item & { transport: Transport }
  /** null while the bookings load: no 待订 or 去订票 until we know. */
  booking: Booking | undefined | null
  members: Member[]
  readOnly: boolean
}

function statusTag(booking: Booking | undefined, item: Item) {
  if (booking?.status === 'booked') return <StatusTag tone="done">{t.status.booked}</StatusTag>
  if (booking?.status === 'dropped') return <StatusTag tone="neutral">{t.status.dropped}</StatusTag>
  if (booking || item.needs_booking) return <StatusTag tone="attention">{t.status.todo}</StatusTag>
  return null
}

const nameOf = (id: string, me: string, members: Member[]) =>
  id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)

/** The other person's version of the booking, in words, for the conflict notice. */
function theirsLine(b: Booking, me: string, members: Member[]): string {
  const status = t.status[b.status]
  const who = b.assignee_member_id ? nameOf(b.assignee_member_id, me, members) : null
  return who ? `${status} · ${t.by(who)}` : status
}

function ownerLine(booking: Booking | undefined, me: string, members: Member[]): string | null {
  if (!booking || booking.status !== 'todo') return null
  const id = booking.assignee_member_id
  if (!id) return t.unclaimed
  return t.by(id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? ''))
}

/** 长途票 (product design §5.6): route, service, times, people, fare, status, "去订票", "标为已订". */
export function TransportCard({ book, item, booking: known, members, readOnly }: Props) {
  const loading = known === null
  const booking = known ?? undefined
  const { id: bookId, me } = book
  const qc = useQueryClient()
  const tr = item.transport
  const toast = useUndoToast()
  const action = useBookingAction(bookId)
  const revert = useRevertChangeSet(bookId)
  const site = bookingSite(tr.booking_rule)
  const owner = ownerLine(booking, me, members)
  const [theirs, setTheirs] = useState<Booking | null>(null)
  const times = t.times(tr.depart_time && formatClock(tr.depart_time), tr.arrive_time && formatClock(tr.arrive_time))

  const markBooked = (b: Booking) => {
    setTheirs(null)
    action.mutate(
      { booking: b, action: 'mark-booked' },
      {
        onSuccess: ({ changeSetId }) =>
          toast.show({
            message: t.bookedToast,
            onUndo: changeSetId
              ? () =>
                  revert.mutate(changeSetId, {
                    onSuccess: (res) => toast.show({ message: revertMessage(res) }),
                    onError: (err) => toast.show({ message: errorText(err) }),
                  })
              : undefined,
          }),
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Booking | undefined) : undefined
          if (isConflict(err) && current) setTheirs(current)
          else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  return (
    <div className="flex flex-col gap-2 rounded-control border border-line-strong p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col">
          <span className="text-label text-ink-3">{t.label}</span>
          <span className="text-body font-semibold">{t.route(tr.from, tr.to)}</span>
          <span className="text-secondary text-ink-2">{t.service(tr.service, tr.number)}</span>
        </div>
        {!loading && statusTag(booking, item)}
      </div>
      <p className="m-0 flex flex-wrap gap-x-2 text-secondary text-ink-2">
        {times && <span className="tabular">{times}</span>}
        <span>{t.pax(tr.pax)}</span>
        {tr.seat_class && <span>{tr.seat_class}</span>}
        {tr.fare && (
          <span>
            {t.farePerPerson} <Money value={tr.fare} book={book} />
          </span>
        )}
      </p>
      {owner && <p className="m-0 text-label text-ink-3">{owner}</p>}
      {tr.reservation_no && <p className="m-0 text-label text-ink-3">{t.reservation(tr.reservation_no)}</p>}
      {tr.seats && <p className="m-0 text-label text-ink-3">{t.seats(tr.seats)}</p>}
      {!loading && site && booking?.status !== 'booked' && (
        <p className="m-0 text-label text-ink-3">
          {t.fillIn(formatMonthDay(item.date), tr.from, tr.to, tr.pax, tr.seat_class)}
        </p>
      )}
      {!readOnly && !loading && (site || booking?.status === 'todo') && (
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
          {booking?.status === 'todo' && !theirs && (
            <Button busy={action.isPending} onClick={() => markBooked(booking)}>
              {t.markBooked}
            </Button>
          )}
        </div>
      )}
      {theirs && (
        <ConflictNotice
          by={theirs.assignee_member_id ? nameOf(theirs.assignee_member_id, me, members) : null}
          theirs={theirsLine(theirs, me, members)}
          onUseTheirs={() => {
            putBookingInCache(qc, bookId, theirs)
            setTheirs(null)
          }}
          onUseMine={() => markBooked(theirs)}
          mineLabel={t.markAnyway}
          busy={action.isPending}
        />
      )}
    </div>
  )
}
