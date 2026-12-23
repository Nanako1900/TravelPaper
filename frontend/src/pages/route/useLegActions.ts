import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import { putLegInCache, useDeleteLeg, useUpsertLeg, type LegUpsert } from '@/api/legs'
import type { Leg } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.route.legEditor

export type LegConflict = { kind: 'save' | 'delete'; theirs: Leg }

/**
 * Leg writes, same pattern as useItemActions. Kept on RoutePage (always
 * mounted) so the undo toast still works after the editor sheet closes.
 */
export function useLegActions(bookId: string, onDone: () => void) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const revert = useRevertChangeSet(bookId)
  const upsert = useUpsertLeg(bookId)
  const del = useDeleteLeg(bookId)
  const [conflict, setConflict] = useState<LegConflict | null>(null)

  // Counts the times the sheet was opened or closed, or the page left: an answer that comes later is not for
  // the leg opened since.
  const turns = useRef(0)
  useEffect(
    () => () => {
      turns.current += 1
    },
    [],
  )
  const reset = () => {
    turns.current += 1
    setConflict(null)
    upsert.reset()
    del.reset()
  }

  const report = (message: string, changeSetId: string | null) =>
    toast.show({
      message,
      onUndo: changeSetId
        ? () =>
            revert.mutate(changeSetId, {
              onSuccess: (res) => toast.show({ message: revertMessage(res) }),
              onError: (err) => toast.show({ message: errorText(err) }),
            })
        : undefined,
    })

  /** The promise (mutateAsync), not mutate's per-call callbacks: those only run for the latest call. */
  const run = (kind: LegConflict['kind'], sent: Promise<{ changeSetId: string | null }>) => {
    const from = turns.current
    const here = () => turns.current === from
    sent.then(
      ({ changeSetId }) => {
        if (here()) onDone()
        report(kind === 'save' ? t.saved : t.deleted, changeSetId)
      },
      (err: unknown) => {
        const current = isApiError(err) ? (err.details.current as Leg | undefined) : undefined
        if (!isConflict(err) || !current) toast.show({ message: errorText(err) })
        else if (here()) setConflict({ kind, theirs: current })
        else {
          putLegInCache(qc, bookId, current)
          toast.show({ message: copy.error.conflictLate })
        }
      },
    )
  }

  /** `body` null = nothing changed. After a conflict `existing` is what is stored now: show that from here on. */
  const save = (body: LegUpsert | null, existing: Leg | null) => {
    setConflict(null)
    if (body) return run('save', upsert.mutateAsync({ body, existing }))
    if (existing) putLegInCache(qc, bookId, existing)
    onDone()
    report(copy.itinerary.editor.noChange, null)
  }

  const remove = (leg: Leg) => {
    setConflict(null)
    run('delete', del.mutateAsync(leg))
  }

  const useTheirs = () => {
    if (!conflict) return
    putLegInCache(qc, bookId, conflict.theirs)
    setConflict(null)
  }

  return {
    save,
    remove,
    conflict,
    /** Call when the sheet opens or closes. */
    reset,
    useTheirs,
    busy: upsert.isPending || del.isPending || revert.isPending,
    saving: upsert.isPending,
    removing: del.isPending,
  }
}

export type LegActions = ReturnType<typeof useLegActions>
