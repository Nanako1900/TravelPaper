import type { ExpenseFields } from '@/api/expenses'
import { Button } from '@/components/ui'
import { copy } from '@/copy'
import { offlineMore } from '@/copy/offlineMore'
import { formatMoney, type MoneyBook } from '@/lib/money'

const t = offlineMore.outbox

/** Where the receipt picked with a queued expense stands. */
export type QueuedReceiptState = 'none' | 'kept' | 'too-big'

interface Props {
  body: ExpenseFields
  book: MoneyBook
  receipt: QueuedReceiptState
  onUndo: () => void
}

/**
 * Shown in the 记一笔 sheet instead of 已记下 when the expense went into the
 * outbox: it is safe on the phone and will be sent by itself. The footer
 * still offers 再记一笔 and 完成.
 */
export function QueuedView({ body, book, receipt, onUndo }: Props) {
  const what = body.description ?? copy.ledger.categories[body.category] ?? ''
  return (
    <div role="status" className="flex flex-col gap-3 rounded-card bg-attention-faint p-card">
      <p className="m-0 flex items-center gap-2 text-section font-bold text-ink">
        <span
          aria-hidden="true"
          className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-attention text-[13px] text-white"
        >
          ↑
        </span>
        {t.queuedTitle}
      </p>
      <p className="m-0 text-body text-ink tabular">
        {copy.ledger.sheet.saved.line(formatMoney(body.amount, book), what)}
      </p>
      <p className="m-0 text-secondary text-ink-2">{t.queuedBody}</p>
      {receipt === 'kept' && <p className="m-0 text-secondary text-ink-2">{t.receiptQueued}</p>}
      {receipt === 'too-big' && <p className="m-0 text-secondary text-payable">{t.receiptTooBig}</p>}
      <Button variant="link" className="self-start" onClick={onUndo}>
        {t.undo}
      </Button>
    </div>
  )
}
