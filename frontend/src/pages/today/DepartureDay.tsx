import { Link, useNavigate } from 'react-router'
import { useDay } from '@/api/books'
import type { Book } from '@/api/types'
import { routes } from '@/app/paths'
import { Card, ErrorState, SectionHeading, Skeleton, TimelineRow } from '@/components/ui'
import { copy } from '@/copy'
import { formatDayLabel } from '@/lib/time'

const t = copy.today.departure
const PREVIEW = 4

/** 出发那天: the first few items of day one and its check hints. */
export function DepartureDay({ book }: { book: Book }) {
  const navigate = useNavigate()
  const day = useDay(book.id, book.start_date)
  const items = day.data?.items ?? []
  const more = items.length - PREVIEW

  return (
    <section aria-labelledby="departure-h" className="flex flex-col gap-3 px-page pt-4">
      <SectionHeading id="departure-h">{t.heading(formatDayLabel(book.start_date))}</SectionHeading>
      {day.isPending && <Skeleton className="h-[160px]" />}
      {day.isError && <ErrorState error={day.error} onRetry={() => day.refetch()} />}
      {day.data && (
        <Card className="flex flex-col gap-3.5">
          {items.length === 0 && <p className="m-0 text-[14px] text-ink-2">{t.empty}</p>}
          {items.slice(0, PREVIEW).map((it) => (
            <TimelineRow
              key={it.id}
              time={it.time}
              title={it.title}
              density="compact"
              onOpen={() => navigate(routes.item(book.id, book.start_date, it.id))}
            />
          ))}
          {day.data.checks.map((c, i) => (
            <p key={i} className="m-0 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention">
              {t.checks[c.kind](c.minutes)}
            </p>
          ))}
          {more > 0 && (
            <Link
              to={routes.day(book.id, book.start_date)}
              className="flex min-h-target items-center text-[14px] font-medium"
            >
              {t.more(more)}
            </Link>
          )}
        </Card>
      )}
    </section>
  )
}
