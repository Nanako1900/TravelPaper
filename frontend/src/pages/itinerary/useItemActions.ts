import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useRef, useState } from 'react'
import { useRevertChangeSet } from '@/api/changes'
import { fetchItineraryDay } from '@/api/days'
import { isApiError } from '@/api/errors'
import {
  putItemInCache,
  useCreateItem,
  useDeleteItem,
  useMoveItem,
  usePatchItem,
  type ItemCreate,
  type ItemPatch,
  type MoveTarget,
} from '@/api/items'
import type { Item } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { formatDayLabel } from '@/lib/time'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.itinerary

export type ItemConflict =
  /** The editor sends it again, from the form as it is then. */
  | { kind: 'save'; theirs: Item }
  /** `again`: do it to the item as it is now. */
  | { kind: 'delete' | 'move'; theirs: Item; again: () => void }

type Write = 'add' | ItemConflict['kind']

interface Callbacks {
  /** After a create or a save. */
  onSaved: (item: Item, created: boolean) => void
  /** After a delete, or a move to another day: the item is no longer on this day. */
  onGone: () => void
}

interface Job<R> {
  write: Write
  sent: Promise<R>
  message: string
  /** Only while the editor it was sent from is still open. */
  then: (res: R) => void
  onConflict?: (theirs: Item) => ItemConflict
}

/**
 * Item writes, following features/bookings/useBookingRowActions.ts: If-Match
 * with the version the user saw, an undo toast that reverts the change set, the
 * other person's version on a conflict, and a toast for anything else.
 *
 * Lives in the page, not in the editor, because what happens after a write is
 * the page's. An answer only acts on the opening of the editor it was sent
 * from (`leave` ends it); after that it is a toast, on whatever page.
 */
export function useItemActions(bookId: string, cb: Callbacks) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const revert = useRevertChangeSet(bookId)
  const create = useCreateItem(bookId)
  const patch = usePatchItem(bookId)
  const del = useDeleteItem(bookId)
  const move = useMoveItem(bookId)
  const [conflict, setConflict] = useState<ItemConflict | null>(null)
  const [pending, setPending] = useState<Write | null>(null)

  // Counts the editors that were closed: an answer that comes later is not for the one opened since.
  const closings = useRef(0)
  const leave = useCallback(() => {
    closings.current += 1
    setConflict(null)
    setPending(null)
  }, [])

  // Promises (mutateAsync) here and in `run`, not mutate's per-call callbacks: those stop when the page is left.
  const undo = (changeSetId: string) =>
    revert.mutateAsync(changeSetId).then(
      (res) => toast.show({ message: revertMessage(res) }),
      (err: unknown) => toast.show({ message: errorText(err) }),
    )

  const run = <R extends { changeSetId: string | null }>({ write, sent, message, then, onConflict }: Job<R>) => {
    const from = closings.current
    const here = () => closings.current === from
    setConflict(null)
    setPending(write)
    sent.then(
      (res) => {
        const { changeSetId } = res
        toast.show({ message, onUndo: changeSetId ? () => void undo(changeSetId) : undefined })
        if (!here()) return
        setPending(null)
        then(res)
      },
      (err: unknown) => {
        if (here()) setPending(null)
        const current = isApiError(err) ? (err.details.current as Item | undefined) : undefined
        if (!isConflict(err) || !current || !onConflict) toast.show({ message: errorText(err) })
        else if (here()) setConflict(onConflict(current))
        else {
          putItemInCache(qc, bookId, current)
          toast.show({ message: copy.error.conflictLate })
        }
      },
    )
  }

  const add = (body: ItemCreate) =>
    run({
      write: 'add',
      sent: create.mutateAsync(body),
      message: t.editor.added,
      then: ({ item }) => cb.onSaved(item, true),
    })

  /** After a conflict `item` is what is stored now: when nothing of mine is left, show that from here on. */
  const save = (item: Item, diff: ItemPatch) => {
    if (Object.keys(diff).length === 0) {
      setConflict(null)
      putItemInCache(qc, bookId, item)
      toast.show({ message: t.editor.noChange })
      cb.onSaved(item, false)
      return
    }
    run({
      write: 'save',
      sent: patch.mutateAsync({ item, patch: diff }),
      message: t.editor.saved,
      then: ({ item: next }) => cb.onSaved(next, false),
      onConflict: (theirs) => ({ kind: 'save', theirs }),
    })
  }

  const remove = (item: Item) =>
    run({
      write: 'delete',
      sent: del.mutateAsync(item),
      message: t.editor.deleted,
      then: cb.onGone,
      onConflict: (theirs) => ({ kind: 'delete', theirs, again: () => remove(theirs) }),
    })

  const moveWhere = (item: Item, date: string, locate: () => Promise<MoveTarget>) => {
    const away = date !== item.date
    run({
      write: 'move',
      sent: locate().then((target) => move.mutateAsync({ item, target })),
      message: away ? t.move.movedTo(formatDayLabel(date)) : t.move.moved,
      then: ({ item: next }) => {
        putItemInCache(qc, bookId, next)
        if (away) cb.onGone()
      },
      onConflict: (theirs) => ({ kind: 'move', theirs, again: () => moveWhere(theirs, date, locate) }),
    })
  }

  const moveTo = (item: Item, target: MoveTarget) => moveWhere(item, target.date, () => Promise.resolve(target))

  /** To another day: after that day's last item (the day is fetched once if not cached). */
  const moveToDay = (item: Item, date: string) =>
    moveWhere(item, date, async () => {
      const target = await fetchItineraryDay(qc, bookId, date)
      const last = target.items.filter((i) => i.id !== item.id).at(-1)
      return { date, after_item_id: last?.id ?? null }
    })

  const useTheirs = () => {
    if (!conflict) return
    putItemInCache(qc, bookId, conflict.theirs)
    setConflict(null)
  }

  return {
    add,
    save,
    remove,
    moveTo,
    moveToDay,
    conflict,
    /** Call when an editor closes, however it does (the editor's own unmount). */
    leave,
    useTheirs,
    busy: pending !== null || revert.isPending,
    saving: pending === 'add' || pending === 'save',
    removing: pending === 'delete',
    moving: pending === 'move',
  }
}

export type ItemActions = ReturnType<typeof useItemActions>
