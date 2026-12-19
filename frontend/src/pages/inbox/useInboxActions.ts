import { useState } from 'react'
import { useAttachmentWrite } from '@/api/attachments'
import type { FilingTargetType } from '@/api/attachments.types'
import { isApiError } from '@/api/errors'
import type { Attachment } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useRemoveAttachment } from '@/features/attachments'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'

const t = copy.inbox.toast

export interface InboxConflict {
  kind: 'file' | 'delete'
  theirs: Attachment
  target: { type: FilingTargetType; id: string } | null
}

export interface FileOptions {
  /** Join the change set that created the expense, so one 撤回 takes both back. */
  changeSet?: string | null
  message?: string
  onDone?: () => void
}

/**
 * Filing and deleting from 待整理, following features/bookings/useBookingRowActions:
 * If-Match with the version seen, an undo toast, a ConflictNotice on a conflict.
 * Lives in the page so the toast outlives the sheets.
 */
export function useInboxActions(bookId: string) {
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const write = useAttachmentWrite(bookId)
  const removal = useRemoveAttachment(bookId)
  const [conflict, setConflict] = useState<InboxConflict | null>(null)
  const [error, setError] = useState<string | null>(null)

  const reset = () => {
    setConflict(null)
    setError(null)
    removal.reset()
  }

  const file = (att: Attachment, target: { type: FilingTargetType; id: string }, opts: FileOptions = {}) => {
    reset()
    write.mutate(
      { kind: 'file', attachment: att, target, changeSet: opts.changeSet ?? undefined },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: opts.message ?? t.filed, onUndo: undo(changeSetId) })
          opts.onDone?.()
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Attachment | undefined) : undefined
          if (opts.changeSet) toast.show({ message: t.fileFailed })
          else if (isConflict(err) && current) setConflict({ kind: 'file', theirs: current, target })
          else setError(errorText(err))
        },
      },
    )
  }

  const remove = (att: Attachment, onDone?: () => void) => {
    reset()
    removal.remove(att, onDone)
  }

  const shownConflict: InboxConflict | null =
    conflict ?? (removal.conflict ? { kind: 'delete', theirs: removal.conflict, target: null } : null)

  /** Keep mine: do it again on top of their version. */
  const useMine = (onDone?: () => void) => {
    if (!shownConflict) return
    if (shownConflict.kind === 'delete') remove(shownConflict.theirs, onDone)
    else if (shownConflict.target) file(shownConflict.theirs, shownConflict.target, { onDone })
  }

  return {
    file,
    remove,
    useMine,
    reset,
    conflict: shownConflict,
    error: error ?? removal.error,
    busy: write.isPending || removal.busy,
  }
}

export type InboxActions = ReturnType<typeof useInboxActions>
