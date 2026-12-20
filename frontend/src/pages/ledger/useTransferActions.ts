import { useState } from 'react'
import { isApiError } from '@/api/errors'
import { useTransferWrite, type TransferWrite } from '@/api/ledger'
import type { Transfer } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText, isConflict } from '@/lib/errors'

const t = copy.ledger.settle.toast

function markMessage(onBehalfOf: string | null, done: boolean): string {
  if (done) return t.markDone
  return onBehalfOf ? t.markFor(onBehalfOf) : t.mark
}

export interface TransferConflict {
  key: string
  write: Extract<TransferWrite, { kind: 'confirm' | 'cancel' }>
  theirs: Transfer
}

/** 标为已转 / 确认收到 / 撤回已转, with an undo toast unless it ends confirmed; conflicts kept on the row. */
export function useTransferActions(bookId: string) {
  const toast = useUndoToast()
  const mutation = useTransferWrite(bookId)
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<TransferConflict | null>(null)
  const [pendingKey, setPendingKey] = useState<string | null>(null)

  const run = (key: string, w: TransferWrite) => {
    setConflict(null)
    setPendingKey(key)
    mutation.mutate(w, {
      onSuccess: ({ transfer, changeSetId }) => {
        const done = transfer?.status === 'confirmed'
        const message = w.kind === 'mark' ? markMessage(w.onBehalfOf ?? null, done) : t[w.kind]
        // A confirmed transfer is final: the server never reverts it, so there is no 撤回 to offer.
        toast.show(done ? { message } : { message, onUndo: undo(changeSetId) })
      },
      onError: (err) => {
        const theirs = isApiError(err) ? (err.details.current as Transfer | undefined) : undefined
        if (isConflict(err) && theirs && w.kind !== 'mark') setConflict({ key, write: w, theirs })
        else if (w.kind === 'cancel' && isApiError(err) && err.code === 'forbidden')
          toast.show({ message: t.cancelForbidden })
        else toast.show({ message: errorText(err) })
      },
      onSettled: () => setPendingKey(null),
    })
  }

  const useTheirs = () => setConflict(null)
  const useMine = () => {
    if (conflict) run(conflict.key, { ...conflict.write, transfer: conflict.theirs })
  }

  return { run, conflict, useTheirs, useMine, pendingKey: mutation.isPending ? pendingKey : null }
}
