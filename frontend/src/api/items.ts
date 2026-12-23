import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { DateString, DayDetail, Id, Item } from './types'

const enc = encodeURIComponent

/** The fields a person edits by hand (product design §5.8). JSON Merge Patch. */
export type ItemFields = Pick<
  Item,
  'time' | 'title' | 'type' | 'note' | 'place' | 'participant_ids' | 'needs_booking' | 'highlight'
>

/**
 * A merge patch of the hand-edited fields. `transport` / `stay` are only ever
 * sent as `null`, to clear details that no longer match a new type (the
 * backend refuses a type whose details do not match: `item_type_details_mismatch`).
 */
export type ItemPatch = Partial<ItemFields> & { transport?: null; stay?: null }

/** POST body: `date` plus the item's fields. The server places it by its time, untimed ones last (data-model.md Item.sort). */
export type ItemCreate = ItemFields & { date: DateString }

export interface ItemWriteResult {
  item: Item
  changeSetId: string | null
}

const itemsPath = (bookId: string) => `/books/${enc(bookId)}/items`
const itemPath = (bookId: string, id: string) => `${itemsPath(bookId)}/${enc(id)}`

/** GET …/items/{id}: one item, e.g. to learn which day it is on. */
export function useItem(bookId: string, itemId: string) {
  return useQuery({
    queryKey: keys.item(bookId, itemId),
    queryFn: ({ signal }) => getJson<Item>(itemPath(bookId, itemId), { signal }),
  })
}

export async function createItem(bookId: string, body: ItemCreate): Promise<ItemWriteResult> {
  const res = await request<Item>(itemsPath(bookId), { method: 'POST', body })
  return { item: res.data, changeSetId: res.changeSetId }
}

export async function patchItem(bookId: string, item: Item, patch: ItemPatch): Promise<ItemWriteResult> {
  const res = await request<Item>(itemPath(bookId, item.id), {
    method: 'PATCH',
    body: patch,
    ifMatch: item.version,
  })
  return { item: res.data, changeSetId: res.changeSetId }
}

export async function deleteItem(bookId: string, item: Item): Promise<{ changeSetId: string | null }> {
  const res = await request<null>(itemPath(bookId, item.id), { method: 'DELETE', ifMatch: item.version })
  return { changeSetId: res.changeSetId }
}

export interface MoveTarget {
  date: DateString
  /** null = first of that day */
  after_item_id: Id | null
}

/** POST …/items/{id}/move — an action-style write, so it sends If-Match too (contract decision). */
export async function moveItem(bookId: string, item: Item, target: MoveTarget): Promise<ItemWriteResult> {
  const res = await request<Item>(`${itemPath(bookId, item.id)}/move`, {
    method: 'POST',
    body: target,
    ifMatch: item.version,
  })
  return { item: res.data, changeSetId: res.changeSetId }
}

/** Replace one item in its day's cached detail with what the server answered, unless that version or a newer one is there already. */
export function putItemInCache(qc: QueryClient, bookId: string, next: Item): void {
  qc.setQueryData<DayDetail>(keys.day(bookId, next.date), (old) =>
    old ? { ...old, items: old.items.map((i) => (i.id === next.id && i.version < next.version ? next : i)) } : old,
  )
}

/** Put a new item in its day's cached detail, where its `sort` places it. */
function addItemToCache(qc: QueryClient, bookId: string, item: Item): void {
  qc.setQueryData<DayDetail>(keys.day(bookId, item.date), (old) => {
    if (!old || old.items.some((i) => i.id === item.id)) return old
    const at = old.items.findIndex((i) => i.sort > item.sort)
    const before = at < 0 ? old.items : old.items.slice(0, at)
    return { ...old, items: [...before, item, ...old.items.slice(before.length)] }
  })
}

/** Everything in the book can change with an item: days, checks, legs, bookings. */
function useRefreshBook(bookId: string) {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: keys.book(bookId) })
}

export function useCreateItem(bookId: string) {
  const qc = useQueryClient()
  const refresh = useRefreshBook(bookId)
  return useMutation({
    mutationFn: (body: ItemCreate) => createItem(bookId, body),
    // Not waiting for the book to be read again: the item would be in the list while its form is still open.
    onSuccess: ({ item }) => {
      addItemToCache(qc, bookId, item)
      void refresh()
    },
  })
}

export function usePatchItem(bookId: string) {
  const qc = useQueryClient()
  const refresh = useRefreshBook(bookId)
  return useMutation({
    mutationFn: ({ item, patch }: { item: Item; patch: ItemPatch }) => patchItem(bookId, item, patch),
    onSuccess: ({ item }) => {
      putItemInCache(qc, bookId, item)
      void refresh()
    },
  })
}

export function useDeleteItem(bookId: string) {
  const refresh = useRefreshBook(bookId)
  return useMutation({ mutationFn: (item: Item) => deleteItem(bookId, item), onSuccess: refresh })
}

export function useMoveItem(bookId: string) {
  const refresh = useRefreshBook(bookId)
  return useMutation({
    mutationFn: ({ item, target }: { item: Item; target: MoveTarget }) => moveItem(bookId, item, target),
    onSuccess: refresh,
  })
}
