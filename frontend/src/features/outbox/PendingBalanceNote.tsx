import { useMembers } from '@/api/books'
import { useRates } from '@/api/ledger'
import type { BalanceSummary, Book } from '@/api/types'
import { offlineMore } from '@/copy/offlineMore'
import { copy } from '@/copy'
import { formatMoney } from '@/lib/money'
import { pendingNetChange } from './estimate'
import { useOutboxItems } from './useOutboxItems'

const t = offlineMore.outbox

/**
 * Under my balance while expenses wait in the outbox: the server's numbers
 * do not count them yet. Says how many, and — computed on the phone with the
 * same rules, marked as an estimate — where my balance would land.
 */
export function PendingBalanceNote({ book, summary }: { book: Book; summary: BalanceSummary }) {
  const { items } = useOutboxItems(book.id)
  const members = useMembers(book.id).data?.items
  const rates = useRates(book.id).data
  // Refused ones will not count unless fixed; the rest are on their way.
  const counted = items.filter((i) => i.state !== 'failed' && !i.created)
  if (items.length === 0) return null
  const change =
    counted.length > 0 && members && rates
      ? pendingNetChange(
          counted.map((i) => i.body),
          book.me,
          members,
          book.settle_currency,
          rates.rates,
        )
      : null
  const net = change === null ? null : summary.my_net.amount + change
  const s = copy.ledger.summary
  const where =
    net === null
      ? null
      : net === 0
        ? s.even
        : net > 0
          ? s.othersOweMe(formatMoney({ amount: net, currency: book.settle_currency }, book))
          : s.iOwe(formatMoney({ amount: -net, currency: book.settle_currency }, book))
  return (
    <p className="m-0 text-secondary text-attention">
      {t.summaryNote(items.length)}
      {where && change !== 0 && ` ${t.summaryEstimate(where.replace(/。$/, ''))}`}
    </p>
  )
}
