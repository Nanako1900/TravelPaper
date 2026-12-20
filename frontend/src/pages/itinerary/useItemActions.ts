import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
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
  type ItemFields,
  type ItemPatch,
  type MoveTarget,
} from '@/api/items'
import type { Item } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText, isConflict } from '@/lib/errors'
import { formatDayLabel } from '@/lib/time'
import { diffItem } from './itemForm'
import { revertMessage } from '@/features/changes/revertMessage'

const t = copy.itinerary

export type ItemConflict =
  /** `patch`: only what this user changed relative to the version they saw. */
  | { kind: 'save'; theirs: Item; patch: ItemPatch }
  | { kind: 'delete'; theirs: Item }
  | { kind: 'move'; theirs: Item; target: MoveTarget }

interface Callbacks {
  /** After a create or a save. */
  onSaved: (item: Item, created: boolean) => void
  /** After a delete, or a move to another day: the item is no longer on this day. */
  onGone: () => void
}

/**
 * Item writes, following pages/today/useBookingRowActions.ts: If-Match with the
 * version the user saw, an undo toast that reverts the change set, the other
 * person's version on a conflict, and a toast for anything else.
 *
 * Lives in DayView, not in the editor: the bottom sheet unmounts the editor
 * when it closes, and the undo toast must still be able to revert.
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
  /** While "挪到另一天" fetches the target day, before the move itself is sent. */
  const [locating, setLocating] = useState(false)

  const done = (message: string, changeSetId: string | null) =>
    toast.show({
      message,
      onUndo: changeSetId
        ? () =>
            revert.mutate(changeSetId, {
              onSuccess: (res) => toast.show({ message: revertMessage(res) }),
              onError: (err) => toast.show({ message: errorText(err) }),
            })
        : undefined,
    })

  const failed = (err: unknown, onConflict: (theirs: Item) => ItemConflict) => {
    const current = isApiError(err) ? (err.details.current as Item | undefined) : undefined
    if (isConflict(err) && current) setConflict(onConflict(current))
    else toast.show({ message: errorText(err) })
  }

  const add = (body: ItemCreate) =>
    create.mutate(body, {
      onSuccess: ({ item, changeSetId }) => {
        done(t.editor.added, changeSetId)
        cb.onSaved(item, true)
      },
      onError: (err) => toast.show({ message: errorText(err) }),
    })

  const save = (item: Item, fields: ItemFields) => sendPatch(item, diffItem(item, fields))

  const sendPatch = (item: Item, diff: ItemPatch) => {
    setConflict(null)
    if (Object.keys(diff).length === 0) {
      toast.show({ message: t.editor.noChange })
      cb.onSaved(item, false)
      return
    }
    patch.mutate(
      { item, patch: diff },
      {
        onSuccess: ({ item: next, changeSetId }) => {
          done(t.editor.saved, changeSetId)
          cb.onSaved(next, false)
        },
        onError: (err) => failed(err, (theirs) => ({ kind: 'save', theirs, patch: diff })),
      },
    )
  }

  const remove = (item: Item) => {
    setConflict(null)
    del.mutate(item, {
      onSuccess: ({ changeSetId }) => {
        done(t.editor.deleted, changeSetId)
        cb.onGone()
      },
      onError: (err) => failed(err, (theirs) => ({ kind: 'delete', theirs })),
    })
  }

  const moveTo = (item: Item, target: MoveTarget) => {
    setConflict(null)
    move.mutate(
      { item, target },
      {
        onSuccess: ({ item: next, changeSetId }) => {
          putItemInCache(qc, bookId, next)
          const away = target.date !== item.date
          done(away ? t.move.movedTo(formatDayLabel(target.date)) : t.move.moved, changeSetId)
          if (away) cb.onGone()
        },
        onError: (err) => failed(err, (theirs) => ({ kind: 'move', theirs, target })),
      },
    )
  }

  /** To another day: after that day's last item (the day is fetched once if not cached). */
  const moveToDay = async (item: Item, date: string) => {
    if (locating || move.isPending) return
    setLocating(true)
    try {
      const target = await fetchItineraryDay(qc, bookId, date)
      const last = target.items.filter((i) => i.id !== item.id).at(-1)
      moveTo(item, { date, after_item_id: last?.id ?? null })
    } catch (err) {
      toast.show({ message: errorText(err) })
    } finally {
      setLocating(false)
    }
  }

  const useTheirs = () => {
    if (!conflict) return
    putItemInCache(qc, bookId, conflict.theirs)
    setConflict(null)
  }

  const useMine = () => {
    if (!conflict) return
    const { theirs } = conflict
    if (conflict.kind === 'save') sendPatch(theirs, conflict.patch)
    else if (conflict.kind === 'delete') remove(theirs)
    else moveTo(theirs, conflict.target)
  }

  return {
    add,
    save,
    remove,
    moveTo,
    moveToDay,
    conflict,
    clearConflict: () => setConflict(null),
    useTheirs,
    useMine,
    busy: create.isPending || patch.isPending || del.isPending || move.isPending || locating || revert.isPending,
    saving: create.isPending || patch.isPending,
    removing: del.isPending,
    moving: move.isPending || locating,
  }
}

export type ItemActions = ReturnType<typeof useItemActions>
