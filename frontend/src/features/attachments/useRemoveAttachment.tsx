import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useAttachmentWrite } from '@/api/attachments'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import type { Attachment } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'

/**
 * Delete an attachment with If-Match: to the trash, 撤回 in the toast. On a
 * version conflict the latest version is kept for a <ConflictNotice>.
 */
export function useRemoveAttachment(bookId: string, message: string = copy.attachments.toast.removed) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const write = useAttachmentWrite(bookId)
  const [conflict, setConflict] = useState<Attachment | null>(null)
  const [error, setError] = useState<string | null>(null)

  const remove = (att: Attachment, onDone?: () => void) => {
    setConflict(null)
    setError(null)
    write.mutate(
      { kind: 'delete', attachment: att },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message, onUndo: undo(changeSetId) })
          onDone?.()
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Attachment | undefined) : undefined
          if (isConflict(err) && current) {
            // Their version is the one to show from now on (用对方的), and to send next time (还是用我的).
            qc.setQueryData(keys.attachment(bookId, current.id), current)
            setConflict(current)
          } else setError(errorText(err))
        },
      },
    )
  }
  const reset = () => {
    setConflict(null)
    setError(null)
  }
  return { remove, conflict, error, reset, busy: write.isPending }
}
