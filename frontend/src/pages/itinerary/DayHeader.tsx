import { Link } from 'react-router'
import type { Book, DaySummary } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, DateStrip } from '@/components/ui'
import { copy } from '@/copy'
import { DayPhoto } from '@/features/photos'
import { formatDayLabel } from '@/lib/time'

const t = copy.itinerary.day

interface Props {
  book: Book
  day: DaySummary
  readOnly: boolean
  onEditDay: () => void
}

/** The day's head, where 这一天还缺什么 scrolls to for the day's 配图. */
export const DAY_HEAD_ID = 'day-head'

/** The row of days. It stays put while the day under it changes (README "Page transitions"). */
export function DayStrip(props: { dates: string[]; date: string; onSelectDate: (date: string) => void }) {
  return (
    <div className="px-page pt-3">
      <DateStrip dates={props.dates} selected={props.date} onSelect={props.onSelectDate} />
    </div>
  )
}

/** The chosen day's head: title, city, where we sleep, and how far it is from the final version. */
export function DayHeader({ book, day, readOnly, onEditDay }: Props) {
  return (
    <>
      <section id={DAY_HEAD_ID} aria-labelledby="day-h" className="flex flex-col gap-1 px-page pt-4">
        <DayPhoto day={day} readOnly={readOnly} />
        <h2 id="day-h" className="m-0 text-section font-bold">
          {t.heading(formatDayLabel(day.date), day.title)}
        </h2>
        <p className="m-0 text-secondary text-ink-2">
          {day.city ? t.city(day.city) : t.noCity}
          {' · '}
          {day.stay_title ? t.stay(day.stay_title) : t.noStay}
        </p>
        <div className="flex flex-wrap items-center gap-x-4">
          {book.baseline && (
            <Link
              to={day.drift > 0 ? routes.compare(book.id, { day: day.date }) : routes.history(book.id)}
              className="flex min-h-target items-center text-secondary font-medium"
            >
              {day.drift > 0 ? t.drift(day.drift) : t.sameAsFinal}
            </Link>
          )}
          {!readOnly && (
            <Button variant="link" onClick={onEditDay}>
              {t.edit}
            </Button>
          )}
        </div>
      </section>
    </>
  )
}
