import { useState } from 'react'
import { useDecideHeld, useRevertChangeSet, useRevertOps, type HeldDecision } from '@/api/changes'
import type { RevertResult } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { revertMessage } from '@/features/changes/revertMessage'
import { errorText } from '@/lib/errors'

const t = copy.activity

/**
 * Writes on one change set: undo all or some of it (keeping the per-operation
 * outcome to show), and confirm or discard it while it is held.
 */
export function useGroupActions(bookId: string, changeSetId: string) {
  const toast = useUndoToast()
  const revertOps = useRevertOps(bookId)
  const revertAgain = useRevertChangeSet(bookId)
  const decide = useDecideHeld(bookId)
  const [outcome, setOutcome] = useState<RevertResult | null>(null)

  /** Undoing is itself a change, so it can be undone from the toast too. */
  const undoOf = (id: string | null) =>
    id
      ? () =>
          revertAgain.mutate(id, {
            onSuccess: (res) => toast.show({ message: revertMessage(res) }),
            onError: (err) => toast.show({ message: errorText(err) }),
          })
      : undefined

  const revert = (opIds?: string[], onDone?: (result: RevertResult) => void) =>
    revertOps.mutate(
      { changeSetId, opIds },
      {
        onSuccess: (result) => {
          setOutcome(result)
          const n = result.results.filter((r) => r.outcome === 'reverted').length
          toast.show({ message: n > 0 ? t.undoneToast(n) : t.nothingUndone, onUndo: undoOf(result.changeSetId) })
          onDone?.(result)
        },
        onError: (err) => toast.show({ message: errorText(err) }),
      },
    )

  const settle = (decision: HeldDecision) =>
    decide.mutate(
      { changeSetId, decision },
      {
        onSuccess: ({ changeSetId: applied }) =>
          decision === 'confirm'
            ? toast.show({ message: t.held.confirmed, onUndo: undoOf(applied) })
            : toast.show({ message: t.held.discarded }),
        onError: (err) => toast.show({ message: errorText(err) }),
      },
    )

  return {
    revert,
    outcome,
    confirm: () => settle('confirm'),
    discard: () => settle('discard'),
    busy: revertOps.isPending || decide.isPending,
  }
}
