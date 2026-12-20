import { useState } from 'react'
import {
  useCreateSnapshot,
  useRestoreDifference,
  useRestoreSnapshot,
  useSetFinal,
  type RestoreDone,
  type RestoreTarget,
} from '@/api/history'
import type { CompareEntry, RestoreScope, SnapshotEntry } from '@/api/history.types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'
import { entryKey, entryTitle } from './compareView'

const t = copy.history.toast

/** The last restore: what the server answered, which kind it was, and the titles of what it was asked to restore. */
export interface RestoreOutcome extends RestoreDone {
  kind: 'one' | 'group' | 'version'
  /** `entryKey` → title, for naming skipped things that may be gone from the comparison by now. */
  titles: ReadonlyMap<string, string>
}

const titlesOf = (entries: CompareEntry[]) => new Map(entries.map((e) => [entryKey(e), entryTitle(e)]))

/**
 * Every write on 历史. Restores are change sets, so each toast offers 撤回
 * (an ordinary revert); the last restore's outcome is kept for the page to
 * say what was skipped.
 */
export function useHistoryActions(bookId: string) {
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const restoreDifference = useRestoreDifference(bookId)
  const restoreSnapshot = useRestoreSnapshot(bookId)
  const setFinal = useSetFinal(bookId)
  const create = useCreateSnapshot(bookId)
  const [outcome, setOutcome] = useState<RestoreOutcome | null>(null)
  const fail = (err: unknown) => toast.show({ message: errorText(err) })

  const restored = (res: RestoreDone, kind: RestoreOutcome['kind'], titles: RestoreOutcome['titles']) => {
    setOutcome({ ...res, kind, titles })
    toast.show({ message: res.restored > 0 ? t.restored(res.restored) : t.nothing, onUndo: undo(res.changeSetId) })
  }

  const restore = (target: RestoreTarget, kind: 'one' | 'group', entries: CompareEntry[]) =>
    restoreDifference.mutate(target, {
      onSuccess: (res) => restored(res, kind, titlesOf(entries)),
      onError: (err) => (isConflict(err) ? toast.show({ message: t.conflict }) : fail(err)),
    })

  const makeFinal = (snapshotId: string, name: string | undefined, onSuccess: () => void, onError = fail) =>
    setFinal.mutate({ snapshotId, name }, { onSuccess, onError })

  return {
    outcome,
    clearOutcome: () => setOutcome(null),
    busy: restoreDifference.isPending || restoreSnapshot.isPending || setFinal.isPending || create.isPending,
    /** One difference, back as `from` had it: one request, with the version seen now. */
    restoreOne: (from: string, entry: CompareEntry) => restore({ from, entry }, 'one', [entry]),
    /** Every change of one change set (按改动组): the server skips what was changed since. */
    restoreGroup: (changeSetId: string, entries: CompareEntry[]) => restore({ changeSetId }, 'group', entries),
    restoreVersion: (snapshotId: string, scopes: RestoreScope[], onDone: () => void) =>
      restoreSnapshot.mutate(
        { snapshotId, scopes },
        {
          onSuccess: (res) => {
            onDone()
            restored(res, 'version', new Map())
          },
          onError: fail,
        },
      ),
    /**
     * Make a version the 定稿: the server copies it into a new `final` snapshot.
     * An automatic one has no name, so its worded name goes along. Undo makes
     * the previous 定稿 current again, when there was one.
     */
    setFinal: (snapshot: SnapshotEntry, displayName: string, previous: SnapshotEntry | undefined) =>
      makeFinal(snapshot.id, snapshot.name ? undefined : displayName, () =>
        toast.show({
          message: t.finalSet,
          onUndo: previous ? () => makeFinal(previous.id, undefined, () => undefined) : undefined,
        }),
      ),
    save: (name: string, final: boolean, onDone: () => void) =>
      create.mutate(
        { name },
        {
          onSuccess: (snap) => {
            onDone()
            if (!final) return toast.show({ message: t.saved(snap.name ?? name) })
            // The server does not take `final` on POST /snapshots yet, so 存为定稿 is two steps:
            // save, then set-final on the new snapshot. Once it accepts `final: true`, send that instead.
            makeFinal(
              snap.id,
              undefined,
              () => toast.show({ message: t.savedFinal }),
              () => toast.show({ message: t.savedNotFinal(snap.name ?? name) }),
            )
          },
          onError: fail,
        },
      ),
  }
}
