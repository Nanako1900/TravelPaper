import type { Expense } from '@/api/types'
import { Button } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney, type MoneyBook } from '@/lib/money'

const t = copy.ledger.sheet.saved

/** Where the receipt picked with the expense stands. */
export type ReceiptState = 'none' | 'uploading' | 'done' | { error: string }

interface Props {
  expense: Expense
  book: MoneyBook
  receipt: ReceiptState
  onUndo: () => void
  onRetryReceipt: () => void
}

/**
 * Shown in the sheet right after 记下: what was recorded, 撤回, and how the
 * receipt went. The footer then offers 再记一笔 and 完成.
 */
export function SavedView({ expense, book, receipt, onUndo, onRetryReceipt }: Props) {
  const what = expense.description ?? copy.ledger.categories[expense.category] ?? ''
  return (
    <div role="status" className="flex flex-col gap-3 rounded-card bg-done-soft p-card">
      <p className="m-0 flex items-center gap-2 text-section font-bold text-done">
        <span
          aria-hidden="true"
          className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-done text-[13px] text-white"
        >
          ✓
        </span>
        {t.title}
      </p>
      <p className="m-0 text-body text-ink tabular">{t.line(formatMoney(expense.amount, book), what)}</p>
      {receipt === 'uploading' && <p className="m-0 text-secondary text-ink-2">{t.receiptUploading}</p>}
      {receipt === 'done' && <p className="m-0 text-secondary text-ink-2">{t.receiptDone}</p>}
      {typeof receipt === 'object' && (
        <div className="flex flex-col gap-1">
          <p className="m-0 text-secondary text-payable">{t.receiptFailed(receipt.error)}</p>
          <Button variant="link" className="self-start" onClick={onRetryReceipt}>
            {t.receiptRetry}
          </Button>
        </div>
      )}
      <Button variant="link" className="self-start" onClick={onUndo} disabled={receipt === 'uploading'}>
        {t.undo}
      </Button>
    </div>
  )
}
