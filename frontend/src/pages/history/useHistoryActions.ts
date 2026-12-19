import { useState } from 'react'
import { useCreateSnapshot, useRestoreEntries, useRestoreSnapshot, useSetFinal, type RestoreDone } from '@/api/history'
import type { CompareEntryView, RestoreScope, SnapshotEntry } from '@/api/history.types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText } from '@/lib/errors'
import { restoreTargets } from './compareView'

const t = copy.history.toast

/**
 * Every write on 历史. Restores are change sets, so each toast offers 撤回
 * (an ordinary revert); the last restore's per-difference outcome is kept for
 * the page to say what was skipped.
 */
export function useHistoryActions(bookId: string) {
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const restoreEntries = useRestoreEntries(bookId)
  const restoreSnapshot = useRestoreSnapshot(bookId)
  const setFinal = useSetFinal(bookId)
  const create = useCreateSnapshot(bookId)
  const [outcome, setOutcome] = useState<RestoreDone | null>(null)
  const fail = (err: unknown) => toast.show({ message: errorText(err) })

  const restored = (res: RestoreDone) => {
    setOutcome(res)
    const n = res.results.filter((r) => r.outcome === 'restored').length
    toast.show({ message: n > 0 ? t.restored(n) : t.nothing, onUndo: undo(res.changeSetId) })
  }

  return {
    outcome,
    clearOutcome: () => setOutcome(null),
    busy: restoreEntries.isPending || restoreSnapshot.isPending || setFinal.isPending || create.isPending,
    restore: (from: string, entries: CompareEntryView[]) =>
      restoreEntries.mutate({ from, entries: restoreTargets(entries) }, { onSuccess: restored, onError: fail }),
    restoreVersion: (snapshotId: string, scopes: RestoreScope[], onDone: () => void) =>
      restoreSnapshot.mutate(
        { snapshotId, scopes },
        {
          onSuccess: (res) => {
            onDone()
            restored(res)
          },
          onError: fail,
        },
      ),
    /** Undo puts the previous 定稿 back, when there was one. */
    setFinal: (snapshotId: string, previous: SnapshotEntry | undefined) =>
      setFinal.mutate(snapshotId, {
        onSuccess: () =>
          toast.show({
            message: t.finalSet,
            onUndo: previous ? () => setFinal.mutate(previous.id, { onError: fail }) : undefined,
          }),
        onError: fail,
      }),
    save: (name: string, final: boolean, onDone: () => void) =>
      create.mutate(final ? { name, final } : { name }, {
        onSuccess: (snap) => {
          onDone()
          toast.show({ message: final ? t.savedFinal : t.saved(snap.name ?? name) })
        },
        onError: fail,
      }),
  }
}
