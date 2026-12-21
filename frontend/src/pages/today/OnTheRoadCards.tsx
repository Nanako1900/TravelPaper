import type { Book, Booking, DayDetail, Item, Leg } from '@/api/types'
import { Card, LegConnector, SectionHeading, StatusTag, TimelineRow } from '@/components/ui'
import { copy } from '@/copy'
import { navigateUrl } from '@/lib/maps'
import { formatClock } from '@/lib/time'

const t = copy.today.during

function NavigateLink({ item }: { item: Item }) {
  const url = item.place ? navigateUrl(item.place) : null
  if (!url || !item.place) return null
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={t.navigateTo(item.place.name)}
      className="flex min-h-target items-center text-[14px] font-semibold"
    >
      {t.navigate}
    </a>
  )
}

/** 下一站: what is next, and how to get there (the leg and its map link). */
export function NextStop({
  book,
  next,
  leg,
  allDone,
  onOpen,
}: {
  book: Book
  next: Item | null
  leg: Leg | null
  allDone: boolean
  /** Opens the item's detail. */
  onOpen: (itemId: string) => void
}) {
  return (
    <section aria-labelledby="next-h" className="flex flex-col gap-3 px-page pt-5">
      <SectionHeading id="next-h">{t.nextHeading}</SectionHeading>
      <Card className="flex flex-col gap-1">
        {!next && <p className="m-0 text-body text-ink-2">{allDone ? t.allDone : t.noTimeNext}</p>}
        {next && (
          <>
            <TimelineRow
              time={next.time}
              title={next.title}
              note={next.place?.name}
              density="compact"
              onOpen={() => onOpen(next.id)}
            />
            {leg ? (
              <LegConnector leg={leg} book={book} />
            ) : (
              <p className="m-0 py-1 pl-[25px] text-secondary text-ink-3">{t.noLeg}</p>
            )}
            <NavigateLink item={next} />
          </>
        )}
      </Card>
    </section>
  )
}

/** 今晚住: the stay, check-in time on the day we arrive, and its confirmation number. */
export function TonightStay({
  detail,
  stayItem,
  booking,
  today,
}: {
  detail: DayDetail
  stayItem: Item | null
  booking: Booking | null
  today: string
}) {
  const name = stayItem?.place?.name ?? stayItem?.title ?? detail.day.stay_title
  const confirmation = booking?.confirmation_no ?? stayItem?.stay?.confirmation_no ?? null
  const checkIn = stayItem?.stay?.check_in_date === today ? stayItem.stay.check_in_time : null
  return (
    <section aria-labelledby="stay-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="stay-h">{t.stayHeading}</SectionHeading>
      <Card className="flex flex-col gap-1">
        {!name && <p className="m-0 text-body text-ink-2">{t.noStay}</p>}
        {name && (
          <>
            <span className="text-body font-semibold">{name}</span>
            {checkIn && <span className="tabular text-secondary text-ink-2">{t.checkIn(formatClock(checkIn))}</span>}
            {confirmation && <span className="tabular text-secondary text-ink-2">{t.confirmation(confirmation)}</span>}
            {stayItem && <NavigateLink item={stayItem} />}
          </>
        )}
      </Card>
    </section>
  )
}

/** 今天要出示的: today's bookings with their confirmation numbers (product design §11.6). */
export function TodayBookings({ bookings, items }: { bookings: Booking[]; items: Item[] }) {
  return (
    <section aria-labelledby="today-bookings-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="today-bookings-h">{t.bookingsHeading}</SectionHeading>
      {bookings.length === 0 ? (
        <p className="m-0 rounded-card border border-line bg-surface p-card text-[14px] text-ink-2">{t.noBookings}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {bookings.map((b) => {
            const item = items.find((i) => i.id === b.item_id)
            const no = b.confirmation_no ?? item?.transport?.reservation_no ?? null
            return (
              <li key={b.id} className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
                <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
                  <span className="text-body font-semibold">{b.title}</span>
                  {b.status === 'booked' && (
                    <span className="tabular text-secondary text-ink-2">
                      {no ? t.confirmation(no) : t.noConfirmation}
                    </span>
                  )}
                </div>
                {b.status === 'todo' && <StatusTag tone="attention">{t.notBooked}</StatusTag>}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
