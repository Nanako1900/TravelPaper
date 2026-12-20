import { useState } from 'react'
import { ApiError } from '@/api/errors'
import type { ExpenseFields } from '@/api/expenses'
import type { Book, Member } from '@/api/types'
import { BottomSheet, Button, Money, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { offlineMore } from '@/copy/offlineMore'
import { nameOf } from '@/features/ledger/people'
import { errorText } from '@/lib/errors'
import { formatMoney } from '@/lib/money'
import { syncOutboxNow } from '@/lib/outboxSummary'
import { formatMonthDay } from '@/lib/time'
import { discardQueued, dropReceipt, retryQueued } from './ops'
import type { QueuedError, QueuedExpense } from './store'
import { useOutboxItems } from './useOutboxItems'

const t = offlineMore.outbox

type Shown = 'waiting' | 'sending' | 'failed' | 'check'

function shownState(item: QueuedExpense, sending: string | null): Shown {
  return item.key === sending ? 'sending' : item.state
}

const TONE = { waiting: 'attention', sending: 'neutral', failed: 'removed', check: 'attention' } as const

function reasonOf(e: QueuedError | null): string {
  return errorText(new ApiError(e?.status ?? 0, (e?.code ?? 'unknown') as ApiError['code'], '', { rule: e?.rule }))
}

const whatOf = (body: ExpenseFields) => body.description ?? copy.ledger.categories[body.category] ?? ''

interface Props {
  book: Book
  members: Member[]
  /** 改一改: open 记一笔 on it. */
  onEdit: (item: QueuedExpense) => void
}

/**
 * 还没同步: my expenses of this book still in the outbox, above the 明细,
 * each tagged 待同步 / 正在同步 / 没记上 / 请核对. Tapping one says why and
 * what can be done. Nothing when there are none.
 */
export function PendingExpenses({ book, members, onEdit }: Props) {
  const { items, sending } = useOutboxItems(book.id)
  const [open, setOpen] = useState<string | null>(null)
  const current = items.find((i) => i.key === open) ?? null
  if (items.length === 0) return null
  return (
    <section aria-labelledby="ledger-pending" className="flex flex-col gap-3 px-page pt-6">
      <h2 id="ledger-pending" className="m-0 text-section font-bold">
        {t.heading}
      </h2>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {items.map((item) => {
          const state = shownState(item, sending)
          const what = whatOf(item.body)
          const payer = item.body.payers[0]?.member_id
          return (
            <li key={item.key} className="border-b border-divider last:border-b-0">
              <button
                type="button"
                onClick={() => setOpen(item.key)}
                aria-label={t.open(what)}
                className="flex min-h-target w-full items-start gap-3 px-4 py-3 text-left"
              >
                <span className="flex min-w-0 flex-1 flex-col gap-1">
                  <span className="text-body font-semibold">{what}</span>
                  <span className="text-secondary text-ink-3">
                    {formatMonthDay(item.body.date)} ·{' '}
                    {copy.ledger.list.paidBy(payer ? nameOf(payer, book.me, members) : '')}
                  </span>
                  <StatusTag tone={TONE[state]} className="self-start">
                    {t.tag[state]}
                  </StatusTag>
                </span>
                <Money value={item.body.amount} book={book} className="flex-none text-body font-semibold" />
              </button>
            </li>
          )
        })}
      </ul>
      {current && (
        <PendingSheet
          item={current}
          book={book}
          sending={current.key === sending}
          onEdit={() => {
            setOpen(null)
            onEdit(current)
          }}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  )
}

interface SheetProps {
  item: QueuedExpense
  book: Book
  sending: boolean
  onEdit: () => void
  onClose: () => void
}

function PendingSheet({ item, book, sending, onEdit, onClose }: SheetProps) {
  const act = (fn: () => Promise<unknown>) => () => void fn().then(onClose)
  const discard = (
    <Button className="text-removed" disabled={sending} onClick={act(() => discardQueued(item.key))}>
      {t.discard}
    </Button>
  )
  let body: string
  let actions: React.ReactNode
  if (item.state === 'failed' && item.created) {
    body = t.receiptFailed(reasonOf(item.error))
    actions = <Button onClick={act(() => dropReceipt(item.key))}>{t.discardReceipt}</Button>
  } else if (item.state === 'failed') {
    body = t.failedBody(reasonOf(item.error))
    actions = (
      <>
        <Button variant="primary" onClick={onEdit}>
          {t.edit}
        </Button>
        {discard}
      </>
    )
  } else if (item.state === 'check') {
    body = t.checkBody
    actions = (
      <>
        <Button onClick={act(() => retryQueued(item.key))}>{t.sendAnyway}</Button>
        {discard}
      </>
    )
  } else {
    body = t.waitingBody
    actions = (
      <>
        <Button
          variant="primary"
          disabled={sending}
          onClick={() => {
            syncOutboxNow()
            onClose()
          }}
        >
          {offlineMore.status.syncNow}
        </Button>
        {discard}
      </>
    )
  }
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.sheetTitle}
      footer={
        <div className="flex flex-wrap gap-2">
          {actions}
          <Button variant="link" onClick={onClose}>
            {t.close}
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-2">
        <p className="m-0 text-body font-semibold tabular">
          {copy.ledger.sheet.saved.line(formatMoney(item.body.amount, book), whatOf(item.body))}
        </p>
        <p className="m-0 text-secondary text-ink-2">{body}</p>
      </div>
    </BottomSheet>
  )
}
