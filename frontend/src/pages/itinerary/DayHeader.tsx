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
  dates: string[]
  day: DaySummary
  readOnly: boolean
  onSelectDate: (date: string) => void
  onEditDay: () => void
}

/** The date strip and the chosen day's head: title, city, where we sleep, and how far it is from the final version. */
export function DayHeader({ book, dates, day, readOnly, onSelectDate, onEditDay }: Props) {
  return (
    <>
      <div className="px-page pt-3">
        <DateStrip dates={dates} selected={day.date} onSelect={onSelectDate} />
      </div>
      <section aria-labelledby="day-h" className="flex flex-col gap-1 px-page pt-4">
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
