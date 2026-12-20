import type { Book } from '@/api/types'
import { Button, Card, StatusTag } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import { personName, type NameContext } from '@/features/history/snapshotName'
import { formatMonthDay, timestampDate } from '@/lib/time'

const t = historyCopy.baseline

interface Props {
  book: Book
  names: NameContext
  /** Open the comparison 定稿 → now, maybe only AI's differences. */
  onView: (aiOnly: boolean) => void
}

/** "定稿于 12/18，之后改了 24 处，其中 23 处经 AI" and the way to see them (product design §10.3). */
export function BaselineBanner({ book, names, onView }: Props) {
  const base = book.baseline
  if (!base) {
    return (
      <Card className="flex flex-col gap-1">
        <p className="m-0 text-[16px] font-semibold">{t.noFinal}</p>
        <p className="m-0 text-secondary text-ink-3">{t.noFinalBody}</p>
      </Card>
    )
  }
  const who = base.set_by_member_id ? personName(base.set_by_member_id, names) : null
  return (
    <Card as="section" aria-label={t.heading} className="flex flex-col gap-2">
      <StatusTag tone="accent" className="self-start">
        {t.finalOn(formatMonthDay(timestampDate(base.set_at, book.timezone)), who)}
      </StatusTag>
      <p className="m-0 text-[16px] font-semibold">
        {base.changes_since === 0 ? t.same : t.changed(base.changes_since, base.ai_changes_since)}
      </p>
      {base.changes_since > 0 && (
        <div className="flex flex-wrap gap-2">
          <Button variant="primary" onClick={() => onView(false)}>
            {t.view}
          </Button>
          {base.ai_changes_since > 0 && <Button onClick={() => onView(true)}>{t.viewAi}</Button>}
        </div>
      )}
    </Card>
  )
}
