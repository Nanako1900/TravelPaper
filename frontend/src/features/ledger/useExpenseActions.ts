import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { isApiError } from '@/api/errors'
import {
  putExpenseInCache,
  useExpenseWrite,
  writeExpense,
  type ExpenseFields,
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
}

/** Whether the sheet that sent the write is still the one open: an answer can come after it was closed. */
export type Here = () => boolean

export interface RunOptions {
  /** After a successful write (the toast is already shown). */
  onDone?: (res: ExpenseWriteResult, here: Here) => void
  /** After a write that failed (already said). */
  onFailed?: () => void
  /** No toast: the caller says it itself (the 记一笔 sheet's 已记下 view). */
  quiet?: boolean
  /**
   * 记一笔 only: without a network the new expense is kept in the outbox
   * (features/outbox) instead of failing; called with its key. Without this
   * option a create is sent once, as any other write.
   */
  onQueued?: (key: string, here: Here) => void
  /** The receipt picked with it, kept with the expense if it is queued. */
  receipt?: File | null
}

/**
 * Expense writes, following features/bookings/useBookingRowActions:
 * If-Match with the version the person saw, an undo toast that reverts the
 * change set, both versions kept on a conflict, any other error said in Chinese.
 * Lives in the page that hosts the sheet, so the undo outlives the sheet.
 * An answer that comes after the sheet was closed, or the page left, is said
 * in a toast and never touches the sheet opened since.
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

  // Counts the times the sheet was opened or closed, and the page left.
  const turns = useRef(0)
  useEffect(
    () => () => {
      turns.current += 1
    },
    [],
  )

  const run = (w: ExpenseWrite, opts: RunOptions = {}) => {
    setConflict(null)
    setError(null)
    queueing.current = opts.onQueued ? { receipt: opts.receipt ?? null } : null
    const from = turns.current
    const here = () => turns.current === from
    // mutateAsync, not mutate: mutate's per-call callbacks only run for the latest call, on a page still open.
    mutation.mutateAsync(w).then(
      (res) => {
        if (res.queued) return opts.onQueued?.(res.queued, here)
        if (!opts.quiet) toast.show({ message: t[w.kind], onUndo: undo(res.changeSetId) })
        opts.onDone?.(res, here)
      },
      (err: unknown) => {
        opts.onFailed?.()
        const current = isApiError(err) ? (err.details.current as Expense | undefined) : undefined
        if (!isConflict(err) || !current || w.kind === 'create') {
          if (here()) setError(errorText(err))
          else toast.show({ message: errorText(err) })
        } else if (here()) setConflict({ kind: w.kind, theirs: current })
        else {
          putExpenseInCache(qc, bookId, current)
          toast.show({ message: copy.error.conflictLate })
        }
      },
    )
  }

  /** Keep theirs: the sheet and the lists show their version from here on. */
  const useTheirs = (theirs: Expense) => {
    putExpenseInCache(qc, bookId, theirs)
    setConflict(null)
  }

  /** Call when the sheet opens or closes. */
  const reset = () => {
    turns.current += 1
    setConflict(null)
    setError(null)
    mutation.reset()
  }

  return { run, conflict, error, useTheirs, reset, undo, busy: mutation.isPending }
}

export type ExpenseActions = ReturnType<typeof useExpenseActions>
