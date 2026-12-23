import { useEffect, useState } from 'react'
import { isApiError } from '@/api/errors'
import { useTransferWrite, type TransferWrite } from '@/api/ledger'
import { keepReceiptKeys } from '@/api/receiptKeys'
import type { Settlement, Transfer } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorCode, errorText, isConflict } from '@/lib/errors'
import { peopleMore } from '@/copy/peopleMore'

const t = copy.ledger.settle.toast
const more = peopleMore.settle

function doneMessage(w: TransferWrite, done: boolean, created = false): string {
  if (w.kind === 'receive') return created ? more.toastReceived : more.toastReceivedConfirmed
  if (w.kind === 'cancel' && w.receipt) return more.toastCancelReceived
  const by = w.onBehalfOf ?? null
  if (w.kind === 'mark') {
    if (done) return t.markDone
    return by ? t.markFor(by) : t.mark
  }
  if (w.kind === 'confirm') return by ? more.toastConfirmFor(by) : t.confirm
  return by ? more.toastCancelFor(by) : t.cancel
}

export interface TransferConflict {
  key: string
  write: Extract<TransferWrite, { kind: 'confirm' | 'cancel' }>
  theirs: Transfer
}

/** 标为已转 / 已收到 / 确认收到 / 撤回, with an undo toast unless it is final; conflicts kept on the row. */
export function useTransferActions(bookId: string, settlement: Settlement) {
  const toast = useUndoToast()
  const mutation = useTransferWrite(bookId)
  const undo = useUndo(bookId)
  const [conflict, setConflict] = useState<TransferConflict | null>(null)
  /** The payer's 已转 of another amount that kept 已收到 from being recorded. */
  const [alreadySent, setAlreadySent] = useState<Transfer | null>(null)
  const [pendingKey, setPendingKey] = useState<string | null>(null)

  useEffect(() => {
    keepReceiptKeys(
      bookId,
      settlement.transfers.filter((x) => x.status === 'suggested'),
    )
  }, [bookId, settlement])

  const run = (key: string, w: TransferWrite) => {
    setConflict(null)
    setAlreadySent(null)
    setPendingKey(key)
    mutation.mutate(w, {
      onSuccess: ({ transfer, changeSetId, created }) => {
        const done = transfer?.status === 'confirmed'
        const message = doneMessage(w, done, created)
        if (transfer?.id && created) {
          // My own one-step record: only I may take it back, by its id (openapi cancelTransfer).
          const id = transfer.id
          toast.show({ message, onUndo: () => run(id, { kind: 'cancel', transfer, receipt: true }) })
          return
        }
        // A confirmed transfer is final: the server never reverts it, so there is no 撤回 to offer.
        toast.show(done ? { message } : { message, onUndo: undo(changeSetId) })
      },
      onError: (err) => {
        const theirs = isApiError(err) ? (err.details.current as Transfer | undefined) : undefined
        if (isConflict(err) && theirs && (w.kind === 'confirm' || w.kind === 'cancel'))
          setConflict({ key, write: w, theirs })
        else if (w.kind === 'receive' && theirs && errorCode(err) === 'transfer_already_sent') setAlreadySent(theirs)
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

  const dismissAlreadySent = () => setAlreadySent(null)

  return {
    run,
    conflict,
    useTheirs,
    useMine,
    alreadySent,
    dismissAlreadySent,
    pendingKey: mutation.isPending ? pendingKey : null,
  }
}
