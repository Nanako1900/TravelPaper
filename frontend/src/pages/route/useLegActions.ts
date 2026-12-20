import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import { useDeleteLeg, useUpsertLeg, type LegUpsert } from '@/api/legs'
import type { DayDetail, Leg } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.route.legEditor

export type LegConflict = { kind: 'save'; theirs: Leg; body: LegUpsert } | { kind: 'delete'; theirs: Leg }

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

  const done = (message: string, changeSetId: string | null) => {
    onDone()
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
  }

  const failed = (err: unknown, onConflict: (theirs: Leg) => LegConflict) => {
    const current = isApiError(err) ? (err.details.current as Leg | undefined) : undefined
    if (isConflict(err) && current) setConflict(onConflict(current))
    else toast.show({ message: errorText(err) })
  }

  const save = (body: LegUpsert, existing: Leg | null) => {
    setConflict(null)
    upsert.mutate(
      { body, existing },
      {
        onSuccess: ({ changeSetId }) => done(t.saved, changeSetId),
        onError: (err) => failed(err, (theirs) => ({ kind: 'save', theirs, body })),
      },
    )
  }

  const remove = (leg: Leg) => {
    setConflict(null)
    del.mutate(leg, {
      onSuccess: ({ changeSetId }) => done(t.deleted, changeSetId),
      onError: (err) => failed(err, (theirs) => ({ kind: 'delete', theirs })),
    })
  }

  const useTheirs = () => {
    if (!conflict) return
    const theirs = conflict.theirs
    qc.setQueryData<DayDetail>(keys.day(bookId, theirs.date), (old) =>
      old ? { ...old, legs: old.legs.map((l) => (l.id === theirs.id ? theirs : l)) } : old,
    )
    setConflict(null)
  }

  const useMine = () => {
    if (!conflict) return
    if (conflict.kind === 'save') save(conflict.body, conflict.theirs)
    else remove(conflict.theirs)
  }

  return {
    save,
    remove,
    conflict,
    clearConflict: () => setConflict(null),
    useTheirs,
    useMine,
    busy: upsert.isPending || del.isPending || revert.isPending,
    saving: upsert.isPending,
    removing: del.isPending,
  }
}

export type LegActions = ReturnType<typeof useLegActions>
