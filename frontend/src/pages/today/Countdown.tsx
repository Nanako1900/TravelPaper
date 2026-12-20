import type { Book, DaySummary } from '@/api/types'
import { copy } from '@/copy'
import { daysBetween, formatDateSpan, formatDayLabel, todayIn } from '@/lib/time'
import { routeSegments } from './routeSegments'

const t = copy.today

/** "还有 N 天出发", the one-line summary, and the route by city. */
export function Countdown({ book, days, people }: { book: Book; days: DaySummary[]; people: number }) {
  const today = todayIn(book.timezone)
  const left = Math.max(0, daysBetween(today, book.start_date))
  const nights = daysBetween(book.start_date, book.end_date)
  const segments = routeSegments(days, book.end_date)
  return (
    <section aria-labelledby="countdown" className="flex flex-col gap-3.5 px-page pb-1 pt-6">
      <div className="text-label text-ink-3">{t.phaseLine(formatDayLabel(today))}</div>
      <h1 id="countdown" className="m-0 text-display font-bold tracking-[-0.01em]">
        {t.countdown(left)}
      </h1>
      <p className="m-0 text-[14px] leading-[21px] text-ink-2">
        {t.summary(formatDayLabel(book.start_date), formatDayLabel(book.end_date), people, nights)}
      </p>
      {segments.length > 0 && (
        <ol className="m-0 flex list-none flex-wrap rounded-card border border-line bg-surface p-0">
          {segments.map((s, i) => (
            <li key={s.from} className="flex min-w-[33%] flex-1">
              {i > 0 && <span aria-hidden="true" className="my-2.5 w-0 border-l-2 border-dashed border-line-strong" />}
              <div className="flex min-w-0 flex-1 flex-col gap-1 px-4 py-3.5">
                <span className="tabular text-label text-ink-3">{formatDateSpan(s.from, s.to)}</span>
                <span className="text-[20px] font-bold leading-7 break-words">{s.city ?? t.noCity}</span>
                <span className="text-secondary text-ink-2">{t.nights(s.nights)}</span>
                {s.stayTitle && (
                  <span title={s.stayTitle} className="line-clamp-2 text-label break-words text-ink-3">
                    {s.stayTitle}
                  </span>
                )}
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
