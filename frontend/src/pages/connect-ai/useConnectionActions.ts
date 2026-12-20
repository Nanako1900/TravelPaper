import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useDisconnectAi, useUpdateAiConnection } from '@/api/ai'
import type { AiConnection, AiConnectionPatch } from '@/api/ai.types'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import { useUndoToast } from '@/components/ui'
import { ai as aiCopy } from '@/copy/ai'
import { errorText, isConflict } from '@/lib/errors'

const t = aiCopy.toast

/** The connection's current values for the fields a patch touches: what "撤回" puts back. */
function previousOf(conn: AiConnection, patch: AiConnectionPatch): AiConnectionPatch {
  const keysOf = Object.keys(patch) as (keyof AiConnectionPatch)[]
  return Object.fromEntries(keysOf.map((k) => [k, conn[k]])) as AiConnectionPatch
}

export interface PendingConflict {
  current: AiConnection
  patch: AiConnectionPatch
  message: string
}

/**
 * Writes on one AI connection. A change can be undone from the toast (it
 * PATCHes the old values back); a version conflict is kept for the card to
 * show; disconnecting is immediate and final.
 */
export function useConnectionActions(conn: AiConnection) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const update = useUpdateAiConnection()
  const remove = useDisconnectAi()
  const [conflict, setConflict] = useState<PendingConflict | null>(null)

  const undo = (next: AiConnection, back: AiConnectionPatch) => () =>
    update.mutate(
      { id: next.id, version: next.version, patch: back },
      {
        onSuccess: () => toast.show({ message: t.undone }),
        onError: (err) => toast.show({ message: errorText(err) }),
      },
    )

  const save = (patch: AiConnectionPatch, message: string, version = conn.version, onDone?: () => void) => {
    const back = previousOf(conflict?.current ?? conn, patch)
    update.mutate(
      { id: conn.id, version, patch },
      {
        onSuccess: (next) => {
          setConflict(null)
          onDone?.()
          toast.show({ message, onUndo: undo(next, back) })
        },
        onError: (err) => {
          if (isConflict(err) && isApiError(err)) {
            onDone?.()
            setConflict({ current: err.details.current as AiConnection, patch, message })
          } else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  return {
    busy: update.isPending || remove.isPending,
    conflict,
    setHold: (on: boolean) => save({ hold_changes: on }, on ? t.holdOn : t.holdOff),
    saveScope: (patch: AiConnectionPatch, onDone: () => void) => save(patch, t.scopeSaved, conn.version, onDone),
    takeTheirs: () => {
      setConflict(null)
      void qc.invalidateQueries({ queryKey: keys.aiConnections })
    },
    keepMine: () => conflict && save(conflict.patch, conflict.message, conflict.current.version),
    disconnect: (onDone: () => void) =>
      remove.mutate(
        { id: conn.id, version: conn.version },
        {
          onSuccess: () => {
            onDone()
            toast.show({ message: t.disconnected(conn.client_name) })
          },
          onError: (err) => {
            onDone()
            toast.show({ message: errorText(err) })
          },
        },
      ),
  }
}
