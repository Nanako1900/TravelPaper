import { useState } from 'react'
import { isApiError } from '@/api/errors'
import { useExpenseWrite } from '@/api/expenses'
import type { Expense, Money, TaxRefundStatus } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'
import { ReceivedSheet } from './ReceivedSheet'

const t = taxRefundsCopy

export interface RefundStep {
  status: TaxRefundStatus
  refunded?: Money
}

export interface RefundConflict {
  expenseId: string
  step: RefundStep
  theirs: Expense
}

/**
 * One tap moves a purchase one step (product design §6.8): PATCH its
 * `tax_refund` with If-Match, an undo toast, a conflict kept on the row.
 * "已到账" first asks how much actually arrived.
 */
export function useRefundActions(bookId: string) {
  const toast = useUndoToast()
  const write = useExpenseWrite(bookId)
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<RefundConflict | null>(null)
  const [receiving, setReceiving] = useState<Expense | null>(null)

  const step = (expense: Expense, next: RefundStep, onDone?: () => void) => {
    setConflict(null)
    const patch = { tax_refund: { status: next.status, refunded: next.refunded ?? null } }
    write.mutate(
      { kind: 'edit', expense, patch },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: t.toast[next.status] ?? copy.common.saved, onUndo: undo(changeSetId) })
          onDone?.()
        },
        onError: (err) => {
          const theirs = isApiError(err) ? (err.details.current as Expense | undefined) : undefined
          if (isConflict(err) && theirs) setConflict({ expenseId: expense.id, step: next, theirs })
          else toast.show({ message: errorText(err) })
          onDone?.()
        },
      },
    )
  }

  const receiveSheet = receiving && (
    <ReceivedSheet
      expense={receiving}
      busy={write.isPending}
      onClose={() => setReceiving(null)}
      onSubmit={(refunded) => step(receiving, { status: 'refunded', refunded }, () => setReceiving(null))}
    />
  )

  return {
    step,
    receive: (e: Expense) => setReceiving(e),
    receiveSheet,
    conflict,
    useTheirs: () => setConflict(null),
    useMine: () => conflict && step(conflict.theirs, conflict.step),
    pendingId: write.isPending ? (write.variables?.kind === 'edit' ? write.variables.expense.id : null) : null,
  }
}

export type RefundActions = ReturnType<typeof useRefundActions>
