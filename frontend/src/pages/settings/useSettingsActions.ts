import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { keys } from '@/api/keys'
import { useSettingsWrite, type SettingsWrite, type SettingsWriteResult } from '@/api/settings'
import type { Book, Member } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'
import { isApiError } from '@/api/errors'

export interface SettingsConflict {
  /** Which control it belongs to, e.g. `book-name` or `member:<id>`. */
  key: string
  write: SettingsWrite
  /** The stored version, from `details.current`. */
  current: Book | Member
}

export interface RunOptions {
  key: string
  /** Toast after success. */
  done: string
  /** Offer 撤回 (revert the change set). Not for two-person requests: those are cancelled instead. */
  undoable?: boolean
  onDone?: (res: SettingsWriteResult) => void
}

/** The same write against the version the server has now ("还是用我的"). */
function onVersion(write: SettingsWrite, version: number): SettingsWrite {
  if ('book' in write) return { ...write, book: { ...write.book, version } }
  if ('member' in write) return { ...write, member: { ...write.member, version } }
  return write
}

/**
 * Runs settings writes the way every page does (frontend README "Writes"):
 * the version the user saw, an undo toast where it can be undone, a conflict
 * notice on `version_conflict`, the error in words otherwise.
 */
export function useSettingsActions(bookId: string) {
  const qc = useQueryClient()
  const write = useSettingsWrite(bookId)
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<(SettingsConflict & { options: RunOptions }) | null>(null)
  const [pendingKey, setPendingKey] = useState<string | null>(null)

  const run = (w: SettingsWrite, options: RunOptions) => {
    setConflict(null)
    setPendingKey(options.key)
    write.mutate(w, {
      onSuccess: (res) => {
        toast.show({ message: options.done, onUndo: options.undoable ? undo(res.changeSetId) : undefined })
        options.onDone?.(res)
      },
      onError: (err) => {
        const current = isApiError(err) ? (err.details.current as Book | Member | undefined) : undefined
        if (isConflict(err) && current) setConflict({ key: options.key, write: w, current, options })
        else toast.show({ message: errorText(err) })
      },
      onSettled: () => setPendingKey(null),
    })
  }

  return {
    run,
    conflict,
    pendingKey,
    busy: write.isPending,
    /** Keep the other person's version: drop mine. The page shows theirs after the refetch. */
    useTheirs: () => {
      setConflict(null)
      void qc.invalidateQueries({ queryKey: keys.book(bookId) })
    },
    useMine: () => {
      if (conflict) run(onVersion(conflict.write, conflict.current.version), conflict.options)
    },
  }
}

export type SettingsActions = ReturnType<typeof useSettingsActions>
