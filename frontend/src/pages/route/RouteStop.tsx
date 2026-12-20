import type { Book, Booking, Item, Member, Transport } from '@/api/types'
import { Card, NoteText } from '@/components/ui'
import { copy } from '@/copy'
import { navigateUrl } from '@/lib/maps'
import { formatClock, formatItemTime, formatMonthDay } from '@/lib/time'
import { TransportCard } from './TransportCard'

const t = copy.route

interface Props {
  book: Book
  item: Item
  /** null while the bookings load. */
  booking: Booking | undefined | null
  members: Member[]
  readOnly: boolean
}

function timeLabel(item: Item): string {
  const f = formatItemTime(item.time)
  return f.secondary ? `${f.primary}–${f.secondary}` : f.primary
}

function StayInfo({ item }: { item: Item }) {
  const s = item.stay
  if (!s) return null
  const room = t.stay.room(s.room, s.guests)
  return (
    <div className="flex flex-col gap-0.5 rounded-control bg-muted px-3 py-2 text-secondary text-ink-2">
      <span className="text-label text-ink-3">{t.stay.label}</span>
      <span className="tabular">
        {t.stay.checkIn(formatMonthDay(s.check_in_date), s.check_in_time && formatClock(s.check_in_time))}
      </span>
      <span className="tabular">
        {t.stay.checkOut(formatMonthDay(s.check_out_date), s.check_out_time && formatClock(s.check_out_time))}
      </span>
      {room && <span>{room}</span>}
    </div>
  )
}

/** One stop of the day: time, title, place and "导航"; a ticket card for long-distance transport; stay dates. */
export function RouteStop({ book, item, booking, members, readOnly }: Props) {
  const time = timeLabel(item)
  const nav = item.place ? navigateUrl(item.place) : null
  return (
    <Card as="article" aria-label={item.title} className="flex flex-col gap-2.5">
      <div className="flex items-start gap-3">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          {time && <span className="tabular text-secondary text-ink-3">{time}</span>}
          <h3 className="m-0 text-body font-semibold">{item.title}</h3>
          {item.place && <span className="text-secondary text-ink-2">{item.place.name}</span>}
          {item.note && <NoteText text={item.note} className="text-secondary text-ink-3" />}
        </div>
        {item.place && nav && (
          <a
            href={nav}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={t.navigateTo(item.place.name)}
            className="inline-flex min-h-target flex-none items-center rounded-pill border border-accent px-3.5 text-[14px] font-semibold"
          >
            {t.navigate}
          </a>
        )}
      </div>
      {item.transport && (
        <TransportCard
          book={book}
          item={item as Item & { transport: Transport }}
          booking={booking}
          members={members}
          readOnly={readOnly}
        />
      )}
      <StayInfo item={item} />
    </Card>
  )
}
