import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { putBookingInCache, useBookingAction, type BookingAction } from '@/api/bookings'
import { useRevertChangeSet } from '@/api/changes'
import type { Booking } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { isApiError } from '@/api/errors'

export interface Conflict {
  bookingId: string
  action: BookingAction
  theirs: Booking
}

const t = copy.today.bookings

/**
 * The write pattern every page copies:
 *  1. mutate with the version the user saw (If-Match);
 *  2. on success, show "… · 撤回" that reverts the returned change set;
 *  3. on version_conflict, keep both versions and let the user choose;
 *  4. on anything else, a toast with the mapped Chinese error.
 */
export function useBookingRowActions(bookId: string) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const action = useBookingAction(bookId)
  const revert = useRevertChangeSet(bookId)
  const [conflict, setConflict] = useState<Conflict | null>(null)
  const [touched, setTouched] = useState<ReadonlySet<string>>(new Set())

  const run = (booking: Booking, kind: BookingAction) => {
    setConflict(null)
    setTouched((s) => new Set(s).add(booking.id))
    action.mutate(
      { booking, action: kind },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({
            message: kind === 'claim' ? t.claimedToast : t.bookedToast,
            onUndo: changeSetId
              ? () =>
                  revert.mutate(changeSetId, {
                    onSuccess: () => toast.show({ message: t.undone }),
                    onError: (err) => toast.show({ message: errorText(err) }),
                  })
              : undefined,
          })
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Booking | undefined) : undefined
          if (isConflict(err) && current) setConflict({ bookingId: booking.id, action: kind, theirs: current })
          else toast.show({ message: errorText(err) })
        },
      },
    )
  }

  const useTheirs = () => {
    if (!conflict) return
    putBookingInCache(qc, bookId, conflict.theirs)
    setConflict(null)
  }

  const useMine = () => {
    if (conflict) run(conflict.theirs, conflict.action)
  }

  return {
    run,
    conflict,
    useTheirs,
    useMine,
    touched,
    pendingId: action.isPending ? action.variables?.booking.id : undefined,
  }
}
