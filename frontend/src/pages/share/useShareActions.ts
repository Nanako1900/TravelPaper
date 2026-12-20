import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { SharePatch, ShareSettings } from '@/api/book.types'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import { usePutShare } from '@/api/share'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'

const s = copy.book.share

export interface ShareConflict {
  patch: SharePatch
  theirs: ShareSettings
}

/**
 * Settings that can be put back are undoable by writing the old values;
 * turning the link off or rotating it cannot be undone (the old link is gone).
 */
function undoPatch(before: ShareSettings, patch: SharePatch): SharePatch | null {
  if (patch.rotate || patch.enabled !== undefined) return null
  const back: SharePatch = {}
  if (patch.mode !== undefined) back.mode = before.mode
  if (patch.expires_on !== undefined) back.expires_on = before.expires_on
  if (patch.include) {
    back.include = Object.fromEntries(
      Object.keys(patch.include).map((k) => [k, before.include[k as keyof typeof before.include]]),
    )
  }
  return back
}

function message(patch: SharePatch): string {
  if (patch.rotate) return s.rotated
  if (patch.enabled === true) return s.turnedOn
  if (patch.enabled === false) return s.turnedOff
  return s.saved
}

export function useShareActions(bookId: string) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const put = usePutShare(bookId)
  const [conflict, setConflict] = useState<ShareConflict | null>(null)

  const run = (current: ShareSettings, patch: SharePatch, isUndo = false) => {
    setConflict(null)
    put.mutate(
      { current, patch },
      {
        onSuccess: (saved) => {
          const back = isUndo ? null : undoPatch(current, patch)
          toast.show({
            message: isUndo ? copy.common.revert.done : message(patch),
            onUndo: back ? () => run(saved, back, true) : undefined,
          })
        },
        onError: (err) => {
          const theirs = isApiError(err) ? (err.details.current as ShareSettings | undefined) : undefined
          if (isConflict(err) && theirs) setConflict({ patch, theirs })
          else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  const useTheirs = () => {
    if (conflict) qc.setQueryData(keys.share(bookId), conflict.theirs)
    setConflict(null)
  }

  const useMine = () => {
    if (conflict) run(conflict.theirs, conflict.patch)
  }

  return { run, conflict, useTheirs, useMine, busy: put.isPending }
}
