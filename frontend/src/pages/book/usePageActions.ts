import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import { usePageWrite, type PageWrite } from '@/api/pages'
import type { Page } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'

export interface PageConflict {
  pageId: string
  write: Exclude<PageWrite, { kind: 'create' }>
  theirs: Page
}

const t = copy.book.pages.toast

/** The same write against the other person's version. */
function rebase(w: PageConflict['write'], theirs: Page): PageWrite {
  return { ...w, page: theirs }
}

/**
 * Page writes, the way every page writes (README "Writes"): If-Match with
 * the version the user saw, "… · 撤回" on success, the other version on a
 * conflict, a toast for anything else.
 */
export function usePageActions(bookId: string) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const mutation = usePageWrite(bookId)
  const [conflict, setConflict] = useState<PageConflict | null>(null)

  const run = (write: PageWrite, onDone?: () => void) => {
    setConflict(null)
    mutation.mutate(write, {
      onSuccess: ({ changeSetId }) => {
        toast.show({ message: t[write.kind], onUndo: undo(changeSetId) })
        onDone?.()
      },
      onError: (err) => {
        const current = isApiError(err) ? (err.details.current as Page | undefined) : undefined
        if (write.kind !== 'create' && isConflict(err) && current) {
          setConflict({ pageId: write.page.id, write, theirs: current })
          onDone?.()
        } else toast.show({ message: errorText(err) })
      },
    })
  }

  const useTheirs = () => {
    setConflict(null)
    void qc.invalidateQueries({ queryKey: keys.pages(bookId) })
  }

  const useMine = () => {
    if (conflict) run(rebase(conflict.write, conflict.theirs))
  }

  /** The write on the way, to mark its button. */
  const pending = mutation.isPending ? mutation.variables : undefined
  return { run, conflict, useTheirs, useMine, busy: mutation.isPending, pending }
}
