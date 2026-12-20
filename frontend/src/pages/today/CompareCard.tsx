import { Link } from 'react-router'
import type { Book } from '@/api/types'
import { routes } from '@/app/paths'
import { Card, SectionHeading, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { formatMonthDay, timestampDate } from '@/lib/time'

const t = copy.today.compare

/** 和定稿相比: how far the book has drifted from the agreed version (product design §10.3). */
export function CompareCard({ book }: { book: Book }) {
  const base = book.baseline
  return (
    <section aria-labelledby="compare-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading
        id="compare-h"
        aside={
          base && (
            <StatusTag tone="neutral">{t.finalOn(formatMonthDay(timestampDate(base.set_at, book.timezone)))}</StatusTag>
          )
        }
      >
        {t.heading}
      </SectionHeading>
      <Card className="flex flex-col gap-1.5 pb-1.5">
        {!base && (
          <>
            <p className="m-0 text-[16px] font-semibold">{t.noFinal}</p>
            <p className="m-0 text-secondary text-ink-3">{t.noFinalBody}</p>
            <Link to={routes.history(book.id)} className="flex min-h-target items-center text-[14px] font-semibold">
              {t.history}
            </Link>
          </>
        )}
        {base && base.changes_since === 0 && <p className="m-0 pb-2.5 text-[16px] font-semibold">{t.same}</p>}
        {base && base.changes_since > 0 && (
          <>
            <p className="m-0 text-[16px] font-semibold">{t.changed(base.changes_since, base.ai_changes_since)}</p>
            <p className="m-0 text-secondary text-ink-3">
              {t.manual(base.changes_since - base.ai_changes_since)}
              {t.aiOnly}
            </p>
            <Link
              to={routes.compare(book.id, { from: base.snapshot_id })}
              className="flex min-h-target items-center text-[14px] font-semibold"
            >
              {t.view}
            </Link>
          </>
        )}
      </Card>
    </section>
  )
}
