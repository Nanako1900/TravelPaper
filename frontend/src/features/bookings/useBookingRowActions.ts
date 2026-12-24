import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import {
  bookingsQuery,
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
import { afterConflict, afterSaved, toSend, type Conflict } from './conflicts'

export interface RunOptions {
  /** The write is finished with: it succeeded, or it came back as a conflict shown on the row. */
  onSettled?: () => void
  /** Is the row behind something else by now? Then a toast says too that it was not saved. */
  isCovered?: () => boolean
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
 *  3. on version_conflict, keep both versions and let the user choose, on the row
 *     (a toast says it was not saved when the page was left meanwhile). It waits
 *     there until it is saved or given up, also through other writes to the row;
 *  4. on anything else, a toast with the mapped Chinese error.
 */
export function useBookingRowActions(bookId: string) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const mutation = useBookingWrite(bookId)
  const revert = useRevertChangeSet(bookId)
  /** By booking, the latest first. */
  const [conflicts, setConflicts] = useState<ReadonlyMap<string, readonly Conflict[]>>(new Map())
  const [touched, setTouched] = useState<ReadonlySet<string>>(new Set())
  /** Every row with a write on the way (not just the latest: tapping row B must not re-enable row A). */
  const [pending, setPending] = useState<ReadonlyMap<string, BookingWriteKind>>(new Map())

  const left = useRef(false)
  useEffect(() => {
    left.current = false
    return () => {
      left.current = true
    }
  }, [])

  const update = (id: string, change: (waiting: readonly Conflict[]) => readonly Conflict[]) =>
    setConflicts((m) => new Map(m).set(id, change(m.get(id) ?? [])))

  /**
   * `undone`: the booking and the version the undo writes. What waits on it is then measured against that
   * version, but only when the undo took effect and nobody wrote since: anything newer is still to be asked about.
   * `hidden`: a change waits on a row that is gone.
   */
  const undo = (changeSetId: string | null, undone?: { id: string; version: number }, hidden = false) =>
    changeSetId
      ? () =>
          // mutateAsync: the toast outlives the page, and so must its answer.
          void revert.mutateAsync(changeSetId).then(
            (res) => {
              const now = qc.getQueryData(bookingsQuery(bookId).queryKey)?.items.find((b) => b.id === undone?.id)
              if (now && now.version === undone?.version && res.results.every((r) => r.outcome === 'reverted'))
                update(now.id, (waiting) =>
                  waiting.map((c) => (c.theirs.version < now.version ? { ...c, theirs: now } : c)),
                )
              const message = revertMessage(res)
              toast.show({ message: hidden && left.current ? t.waitingLost(message) : message })
            },
            (err: unknown) => toast.show({ message: errorText(err) }),
          )
      : undefined

  /** `write` is what I asked for, `sent` what of it goes out. */
  const send = (booking: Booking, write: BookingWrite, sent: BookingWrite, opts: RunOptions = {}) => {
    setTouched((s) => new Set(s).add(booking.id))
    setPending((m) => new Map(m).set(booking.id, write.kind))
    // mutateAsync, not mutate: mutate's per-call callbacks only run for the latest call.
    mutation
      .mutateAsync({ booking, write: sent })
      .then(
        ({ booking: saved, changeSetId }) => {
          const after = (waiting: readonly Conflict[]) => afterSaved(waiting, write, saved ?? booking)
          const hidden = !saved && after(conflicts.get(booking.id) ?? []).length > 0
          // Every write is one version on, and so is a delete, which answers without the booking.
          const undone = { id: booking.id, version: (saved?.version ?? booking.version + 1) + 1 }
          toast.show({ message: opts.message ?? t[write.kind], onUndo: undo(changeSetId, undone, hidden) })
          update(booking.id, after)
          opts.onSettled?.()
          opts.onSuccess?.(saved)
        },
        (err: unknown) => {
          const current = isApiError(err) ? (err.details.current as Booking | undefined) : undefined
          if (!isConflict(err) || !current) toast.show({ message: errorText(err) })
          else if (left.current) {
            putBookingInCache(qc, bookId, current)
            toast.show({ message: copy.error.conflictLate })
          } else {
            update(booking.id, (waiting) => afterConflict(waiting, write, current))
            if (opts.isCovered?.()) toast.show({ message: copy.error.conflictLate })
            opts.onSettled?.()
          }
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

  const run = (booking: Booking, w: BookingWrite | BookingAction, opts?: RunOptions) => {
    const write = asWrite(w)
    send(booking, write, write, opts)
  }

  /** The conflict waiting for a choice on a row (the latest one, when there are more). */
  const conflictOn = (id: string): Conflict | null => conflicts.get(id)?.[0] ?? null

  const useTheirs = (id: string) => {
    const conflict = conflictOn(id)
    if (!conflict) return
    putBookingInCache(qc, bookId, conflict.theirs)
    update(id, (waiting) => waiting.slice(1))
  }

  const useMine = (id: string) => {
    const conflict = conflictOn(id)
    if (conflict) send(conflict.theirs, conflict.write, toSend(conflict.write, conflict.theirs))
  }

  return {
    run,
    conflictOn,
    useTheirs,
    useMine,
    touched,
    /** Row id → the kind of write on the way for it. */
    pending,
    /** Undo for writes made elsewhere on the page (e.g. adding a booking). */
    undo,
  }
}
