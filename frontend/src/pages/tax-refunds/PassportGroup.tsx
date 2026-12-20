import type { Book, Expense, Member, TaxRefundGroup } from '@/api/types'
import { Button, ConflictNotice, SectionHeading, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { nameOf } from '@/features/ledger/people'
import { formatMoney } from '@/lib/money'
import { formatMonthDay } from '@/lib/time'
import { hintText } from './hints'
import type { RefundActions } from './useRefundActions'

const t = taxRefundsCopy

interface Props {
  book: Book
  members: Member[]
  group: TaxRefundGroup
  actions: RefundActions
}

/** One passport's purchases. The refund follows the passport (product design §6.8). */
export function PassportGroup({ book, members, group, actions }: Props) {
  const id = `passport-${group.passport_member_id}`
  const aside = [
    t.group.estimated(formatMoney(group.estimated, book)),
    group.refunded.amount > 0 ? t.group.refunded(formatMoney(group.refunded, book)) : null,
  ]
    .filter(Boolean)
    .join(' · ')
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id={id} aside={aside}>
        {t.group.heading(nameOf(group.passport_member_id, book.me, members))}
      </SectionHeading>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {group.expenses.map((e) => (
          <RefundRow key={e.id} expense={e} book={book} members={members} actions={actions} />
        ))}
      </ul>
    </section>
  )
}

const TONE = {
  pending_customs: 'attention',
  customs_confirmed: 'attention',
  refunded: 'done',
  failed: 'neutral',
} as const

function RefundRow({
  expense: e,
  book,
  members,
  actions,
}: {
  expense: Expense
  book: Book
  members: Member[]
  actions: RefundActions
}) {
  const tr = e.tax_refund
  if (!tr) return null
  const title = e.description ?? t.row.noDescription
  const conflict = actions.conflict?.expenseId === e.id ? actions.conflict : null
  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3 last:border-b-0">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-body font-semibold">{title}</span>
          <span className="text-secondary text-ink-3">{t.row.bought(tr.store, formatMonthDay(tr.purchase_date))}</span>
          <span className="text-secondary text-ink-3 tabular">
            {t.row.taxIncluded(
              formatMoney(tr.tax_included, book),
              copy.ledger.sheet.taxRates[tr.tax_rate] ?? tr.tax_rate,
            )}
          </span>
          {tr.refund_method && <span className="text-secondary text-ink-3">{t.row.method(tr.refund_method)}</span>}
        </div>
        <div className="flex flex-none flex-col items-end gap-1">
          <StatusTag tone={TONE[tr.status]}>{t.status[tr.status]}</StatusTag>
          {tr.status === 'refunded' && tr.refunded ? (
            <span className="text-secondary font-semibold text-done tabular">
              {t.row.got(formatMoney(tr.refunded, book))}
            </span>
          ) : (
            <span className="text-secondary tabular">
              {tr.hints.some((h) => h.kind === 'below_threshold')
                ? t.row.expectIfQualifies(formatMoney(tr.estimated_refund, book))
                : t.row.expect(formatMoney(tr.estimated_refund, book))}
            </span>
          )}
          {e.split.mode === 'personal' && <StatusTag tone="neutral">{t.row.personal}</StatusTag>}
        </div>
      </div>
      {tr.hints.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 rounded-control bg-attention-faint p-2 text-secondary text-attention">
          {tr.hints.map((h) => (
            <li key={h.kind}>{hintText(h, book)}</li>
          ))}
        </ul>
      )}
      {!book.archived && <Steps expense={e} actions={actions} title={title} />}
      {conflict && conflict.theirs.tax_refund && (
        <ConflictNotice
          by={nameOf(conflict.theirs.updated_by_member_id, book.me, members)}
          theirs={t.theirs(t.status[conflict.theirs.tax_refund.status] ?? '')}
          onUseTheirs={actions.useTheirs}
          onUseMine={actions.useMine}
          mineLabel={t.anyway}
          busy={actions.pendingId !== null}
        />
      )}
    </li>
  )
}

function Steps({ expense, actions, title }: { expense: Expense; actions: RefundActions; title: string }) {
  const status = expense.tax_refund?.status
  const busy = actions.pendingId === expense.id
  if (status !== 'pending_customs' && status !== 'customs_confirmed') return null
  return (
    <div role="group" aria-label={t.row.actionsFor(title)} className="flex flex-wrap gap-2">
      {status === 'pending_customs' ? (
        <Button variant="accent" disabled={busy} onClick={() => actions.step(expense, { status: 'customs_confirmed' })}>
          {t.row.customs}
        </Button>
      ) : (
        <Button variant="accent" disabled={busy} onClick={() => actions.receive(expense)}>
          {t.row.received}
        </Button>
      )}
      <Button disabled={busy} onClick={() => actions.step(expense, { status: 'failed' })}>
        {t.row.failed}
      </Button>
    </div>
  )
}
