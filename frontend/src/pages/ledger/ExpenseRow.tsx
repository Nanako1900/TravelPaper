import type { Book, Expense, Member } from '@/api/types'
import { Money, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { nameOf } from '@/features/ledger/people'
import { formatMoney } from '@/lib/money'
import { formatMonthDay } from '@/lib/time'
import { shareOf } from './listMath'

const t = copy.ledger.list

interface Props {
  expense: Expense
  book: Book
  members: Member[]
  /** When the list is filtered by a person: show that person's share. */
  member: string | null
  onOpen: () => void
}

function paidBy(e: Expense, book: Book, members: Member[]): string {
  const [a, b] = e.payers.map((p) => nameOf(p.member_id, book.me, members))
  return b ? t.paidByTwo(a ?? '', b) : t.paidBy(a ?? '')
}

export function ExpenseRow({ expense: e, book, members, member, onOpen }: Props) {
  // No description: the category says what it was (吃, 交通…), still shown quieter than a written one.
  const title = e.description ?? copy.ledger.categories[e.category] ?? t.noDescription
  const share = member ? shareOf(e, member, members) : null
  const converted = e.amount.currency !== book.settle_currency || e.charged
  return (
    <li className="border-b border-divider last:border-b-0">
      <button
        type="button"
        onClick={onOpen}
        aria-label={t.open(title)}
        className="flex min-h-target w-full items-start gap-3 px-4 py-3 text-left"
      >
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className={e.description ? 'text-body font-semibold' : 'text-body text-ink-3'}>{title}</span>
          <span className="text-secondary text-ink-3">
            {formatMonthDay(e.date)} · {copy.ledger.categories[e.category]} · {paidBy(e, book, members)}
          </span>
          {(e.split.mode === 'personal' || e.tax_refund) && (
            <span className="flex flex-wrap gap-1.5">
              {e.split.mode === 'personal' && <StatusTag tone="neutral">{t.personal}</StatusTag>}
              {e.tax_refund && (
                <StatusTag tone={refundTone(e.tax_refund.status)}>
                  {taxRefundsCopy.status[e.tax_refund.status]}
                </StatusTag>
              )}
            </span>
          )}
          {share !== null && member && (
            <span className="text-secondary text-ink-2 tabular">
              {t.share(
                nameOf(member, book.me, members),
                formatMoney({ amount: share, currency: book.settle_currency }, book),
              )}
            </span>
          )}
        </span>
        <span className="flex flex-none flex-col items-end gap-0.5">
          <Money value={e.amount} book={book} className="text-body font-semibold" />
          {e.effective === null ? (
            <span className="text-label text-attention">{t.cannotConvert}</span>
          ) : (
            converted && (
              <span className="text-label text-ink-3 tabular">{t.approx(formatMoney(e.effective, book))}</span>
            )
          )}
        </span>
      </button>
    </li>
  )
}

function refundTone(status: string) {
  if (status === 'refunded') return 'done' as const
  if (status === 'failed') return 'neutral' as const
  return 'attention' as const
}
