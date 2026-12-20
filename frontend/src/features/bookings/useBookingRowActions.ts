import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import {
  putBookingInCache,
  useBookingWrite,
  type BookingAction,
  type BookingWrite,
  type BookingWriteKind,
} from '@/api/bookings'
import { useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import type { Booking } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { revertMessage } from '@/features/changes/revertMessage'
import { errorText, isConflict } from '@/lib/errors'

export interface Conflict {
  bookingId: string
  action: BookingWriteKind
  write: BookingWrite
  theirs: Booking
}

export interface RunOptions {
  /** The write is finished with: it succeeded, or it came back as a conflict shown on the row. */
  onSettled?: () => void
  /** After a success, with the booking as saved (e.g. to open the expense it recorded). */
  onSuccess?: (booking: Booking | null) => void
  /** Toast text instead of the default for this kind of write. */
  message?: string
}

const t = copy.bookings.toast

const asWrite = (w: BookingWrite | BookingAction): BookingWrite => (typeof w === 'string' ? { kind: w } : w)

/**
 * The write pattern every page copies (shared by 今天 and 预订清单):
 *  1. mutate with the version the user saw (If-Match);
 *  2. on success, show "… · 撤回" that reverts the returned change set;
 *  3. on version_conflict, keep both versions and let the user choose;
 *  4. on anything else, a toast with the mapped Chinese error.
 */
export function useBookingRowActions(bookId: string) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const mutation = useBookingWrite(bookId)
  const revert = useRevertChangeSet(bookId)
  const [conflict, setConflict] = useState<Conflict | null>(null)
  const [touched, setTouched] = useState<ReadonlySet<string>>(new Set())
  /** Every row with a write on the way (not just the latest: tapping row B must not re-enable row A). */
  const [pending, setPending] = useState<ReadonlyMap<string, BookingWriteKind>>(new Map())

  const undo = (changeSetId: string | null) =>
    changeSetId
      ? () =>
          revert.mutate(changeSetId, {
            onSuccess: (res) => toast.show({ message: revertMessage(res) }),
            onError: (err) => toast.show({ message: errorText(err) }),
          })
      : undefined

  const run = (booking: Booking, w: BookingWrite | BookingAction, opts: RunOptions = {}) => {
    const write = asWrite(w)
    setConflict(null)
    setTouched((s) => new Set(s).add(booking.id))
    setPending((m) => new Map(m).set(booking.id, write.kind))
    // mutateAsync, not mutate: mutate's per-call callbacks only run for the latest call.
    mutation
      .mutateAsync({ booking, write })
      .then(
        ({ booking: saved, changeSetId }) => {
          toast.show({ message: opts.message ?? t[write.kind], onUndo: undo(changeSetId) })
          opts.onSettled?.()
          opts.onSuccess?.(saved)
        },
        (err: unknown) => {
          const current = isApiError(err) ? (err.details.current as Booking | undefined) : undefined
          if (isConflict(err) && current) {
            setConflict({ bookingId: booking.id, action: write.kind, write, theirs: current })
            opts.onSettled?.()
          } else toast.show({ message: errorText(err) })
        },
      )
      .finally(() =>
        setPending((m) => {
          const next = new Map(m)
          next.delete(booking.id)
          return next
        }),
      )
  }

  const useTheirs = () => {
    if (!conflict) return
    putBookingInCache(qc, bookId, conflict.theirs)
    setConflict(null)
  }

  const useMine = () => {
    if (conflict) run(conflict.theirs, conflict.write)
  }

  return {
    run,
    conflict,
    useTheirs,
    useMine,
    touched,
    /** Row id → the kind of write on the way for it. */
    pending,
    /** Undo for writes made elsewhere on the page (e.g. adding a booking). */
    undo,
  }
}
