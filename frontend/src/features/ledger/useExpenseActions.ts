import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { isApiError } from '@/api/errors'
import {
  useExpenseWrite,
  writeExpense,
  type ExpenseFields,
  type ExpensePatch,
  type ExpenseWrite,
  type ExpenseWriteResult,
} from '@/api/expenses'
import { keys } from '@/api/keys'
import type { Expense, Me } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { createOrQueue } from '@/features/outbox/queue'
import { errorText, isConflict } from '@/lib/errors'
import { useUndo } from './useUndo'

const t = copy.ledger.sheet.toast

export interface ExpenseConflict {
  kind: 'edit' | 'delete'
  theirs: Expense
  patch: ExpensePatch | null
}

export interface RunOptions {
  /** After a successful write (the toast is already shown). */
  onDone?: (res: ExpenseWriteResult) => void
  /** No toast: the caller says it itself (the 记一笔 sheet's 已记下 view). */
  quiet?: boolean
  /**
   * 记一笔 only: without a network the new expense is kept in the outbox
   * (features/outbox) instead of failing; called with its key. Without this
   * option a create is sent once, as any other write.
   */
  onQueued?: (key: string) => void
  /** The receipt picked with it, kept with the expense if it is queued. */
  receipt?: File | null
}

/**
 * Expense writes, following features/bookings/useBookingRowActions:
 * If-Match with the version the person saw, an undo toast that reverts the
 * change set, both versions kept on a conflict, any other error said in Chinese.
 * Lives in the page that hosts the sheet, so the undo outlives the sheet.
 */
export function useExpenseActions(bookId: string) {
  const toast = useUndoToast()
  const qc = useQueryClient()
  // What the next create may keep for later (set by `run` right before it sends).
  const queueing = useRef<{ receipt: File | null } | null>(null)
  const mutation = useExpenseWrite(bookId, (id, w) => {
    const q = queueing.current
    if (w.kind !== 'create' || !q) return writeExpense(id, w)
    const owner = qc.getQueryData<Me | null>(keys.me)?.id
    return createOrQueue({ bookId: id, body: w.body as ExpenseFields, owner, receipt: q.receipt })
  })
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<ExpenseConflict | null>(null)
  const [error, setError] = useState<string | null>(null)

  const run = (w: ExpenseWrite, opts: RunOptions = {}) => {
    setConflict(null)
    setError(null)
    queueing.current = opts.onQueued ? { receipt: opts.receipt ?? null } : null
    mutation.mutate(w, {
      onSuccess: (res) => {
        if (res.queued) return opts.onQueued?.(res.queued)
        if (!opts.quiet) toast.show({ message: t[w.kind], onUndo: undo(res.changeSetId) })
        opts.onDone?.(res)
      },
      onError: (err) => {
        const current = isApiError(err) ? (err.details.current as Expense | undefined) : undefined
        if (isConflict(err) && current && w.kind !== 'create') {
          setConflict({ kind: w.kind, theirs: current, patch: w.kind === 'edit' ? w.patch : null })
        } else setError(errorText(err))
      },
    })
  }

  /** Keep theirs: the sheet shows their version from here on. */
  const useTheirs = (): Expense | null => {
    const theirs = conflict?.theirs ?? null
    setConflict(null)
    return theirs
  }

  /** Keep mine: send my change again, on top of their version. */
  const useMine = (opts: RunOptions = {}) => {
    if (!conflict) return
    if (conflict.kind === 'delete') run({ kind: 'delete', expense: conflict.theirs }, opts)
    else run({ kind: 'edit', expense: conflict.theirs, patch: conflict.patch ?? {} }, opts)
  }

  const reset = () => {
    setConflict(null)
    setError(null)
  }

  return { run, conflict, error, useTheirs, useMine, reset, undo, busy: mutation.isPending }
}

export type ExpenseActions = ReturnType<typeof useExpenseActions>
