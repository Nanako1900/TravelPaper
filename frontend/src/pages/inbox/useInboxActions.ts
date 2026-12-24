import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { dropFromInbox, useAttachmentWrite } from '@/api/attachments'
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

/**
 * Filing and deleting from 待整理, following features/bookings/useBookingRowActions:
 * If-Match with the version seen, an undo toast, a ConflictNotice on a conflict.
 * Lives in the page so the toast outlives the sheets.
 */
export function useInboxActions(bookId: string) {
  const qc = useQueryClient()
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

  const file = (att: Attachment, target: { type: FilingTargetType; id: string }, onDone?: () => void) => {
    reset()
    write.mutate(
      { kind: 'file', attachment: att, target },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: t.filed, onUndo: undo(changeSetId) })
          onDone?.()
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Attachment | undefined) : undefined
          if (isConflict(err) && current) setConflict({ kind: 'file', theirs: current, target })
          else setError(errorText(err))
        },
      },
    )
  }

  /**
   * File the picture onto the expense just recorded from it, in the change set that created it, so one 撤回
   * takes both back. Also after the page was left (mutateAsync); settles once that is done.
   */
  const fileOntoExpense = (att: Attachment, expenseId: string, changeSet: string | null) =>
    write
      .mutateAsync({
        kind: 'file',
        attachment: att,
        target: { type: 'expense', id: expenseId },
        changeSet: changeSet ?? undefined,
      })
      .then(
        ({ changeSetId }) => {
          dropFromInbox(qc, bookId, att.id)
          toast.show({ message: t.recorded, onUndo: undo(changeSetId) })
        },
        () => toast.show({ message: t.fileFailed }),
      )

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
    else if (shownConflict.target) file(shownConflict.theirs, shownConflict.target, onDone)
  }

  return {
    file,
    fileOntoExpense,
    remove,
    useMine,
    reset,
    conflict: shownConflict,
    error: error ?? removal.error,
    busy: write.isPending || removal.busy,
  }
}

export type InboxActions = ReturnType<typeof useInboxActions>
