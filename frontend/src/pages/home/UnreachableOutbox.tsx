import { Button, SectionHeading, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { offlineMore } from '@/copy/offlineMore'
import { discardQueued } from '@/features/outbox/ops'
import { useOutboxOutside } from '@/features/outbox/useOutboxItems'
import { formatMoney } from '@/lib/money'
import { formatMonthDay } from '@/lib/time'

const t = offlineMore.unreachable
// No book to go by here: always say which yen (JP¥ / CN¥), never a bare ¥.
const ANY_BOOK = { local_currency: 'JPY', settle_currency: 'CNY' }

/**
 * 发不出去的账: my unsent expenses (features/outbox) whose book I can no
 * longer open — I left it, was removed, or it was deleted. The server answers
 * 404 to each, so they would stay 没记上, and count in 「N 笔账待同步」, for
 * good: each gets 丢掉这笔 here, as the 账本 gives it to the others (README
 * "Offline"). `openable`: the books I can open now, from an answer of this
 * launch; `titles`: names I may still know (a deleted book's).
 */
export function UnreachableOutbox({ openable, titles }: { openable: string[]; titles: Record<string, string> }) {
  const items = useOutboxOutside(openable)
  const toast = useUndoToast()
  if (items.length === 0) return null
  const discard = (key: string) =>
    void discardQueued(key).then((done) => toast.show({ message: done ? t.discarded : t.busy }))
  return (
    <section aria-labelledby="unreachable-outbox-h" className="flex flex-col gap-3 px-page">
      <SectionHeading id="unreachable-outbox-h">{t.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-2">{t.body}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {items.map((item) => {
          const what = item.body.description ?? copy.ledger.categories[item.body.category] ?? ''
          return (
            <li key={item.key} className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
              <span className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="text-body font-semibold">{what}</span>
                <span className="text-secondary text-ink-3">
                  {t.line(formatMonthDay(item.body.date), titles[item.bookId] ?? t.someBook)}
                </span>
              </span>
              <span className="flex-none text-body font-semibold tabular">
                {formatMoney(item.body.amount, ANY_BOOK)}
              </span>
              <Button
                className="flex-none text-removed"
                aria-label={t.discardOf(what)}
                onClick={() => discard(item.key)}
              >
                {t.discard}
              </Button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
