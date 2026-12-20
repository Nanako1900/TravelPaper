import { useState } from 'react'
import { isApiError } from '@/api/errors'
import { useExpenseWrite, type ExpensePatch, type ExpenseWrite, type ExpenseWriteResult } from '@/api/expenses'
import type { Expense } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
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
}

/**
 * Expense writes, following features/bookings/useBookingRowActions:
 * If-Match with the version the person saw, an undo toast that reverts the
 * change set, both versions kept on a conflict, any other error said in Chinese.
 * Lives in the page that hosts the sheet, so the undo outlives the sheet.
 */
export function useExpenseActions(bookId: string) {
  const toast = useUndoToast()
  const mutation = useExpenseWrite(bookId)
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<ExpenseConflict | null>(null)
  const [error, setError] = useState<string | null>(null)

  const run = (w: ExpenseWrite, opts: RunOptions = {}) => {
    setConflict(null)
    setError(null)
    mutation.mutate(w, {
      onSuccess: (res) => {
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
