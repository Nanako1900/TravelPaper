import { useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { request } from './client'
import type { ItineraryDay } from './days'
import { keys } from './keys'
import type { DateString, Id, Item } from './types'

const enc = encodeURIComponent

/**
 * ASSUMPTION (contract decision): entities will carry `updated_by_member_id`.
 * Optional until the generated types arrive.
 */
export type ItemWithEditor = Item & { updated_by_member_id?: Id | null }

/** The fields a person edits by hand (product design §5.8). JSON Merge Patch. */
export type ItemFields = Pick<
  Item,
  'time' | 'title' | 'type' | 'note' | 'place' | 'participant_ids' | 'needs_booking' | 'highlight'
>

export type ItemPatch = Partial<ItemFields>

/** POST body. ASSUMPTION: `date` plus any Item field; the server appends to the end of the day. */
export type ItemCreate = ItemFields & { date: DateString }

export interface ItemWriteResult {
  item: ItemWithEditor
  changeSetId: string | null
}

const itemsPath = (bookId: string) => `/books/${enc(bookId)}/items`
const itemPath = (bookId: string, id: string) => `${itemsPath(bookId)}/${enc(id)}`

export async function createItem(bookId: string, body: ItemCreate): Promise<ItemWriteResult> {
  const res = await request<ItemWithEditor>(itemsPath(bookId), { method: 'POST', body })
  return { item: res.data, changeSetId: res.changeSetId }
}

export async function patchItem(bookId: string, item: Item, patch: ItemPatch): Promise<ItemWriteResult> {
  const res = await request<ItemWithEditor>(itemPath(bookId, item.id), {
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
  const res = await request<ItemWithEditor>(`${itemPath(bookId, item.id)}/move`, {
    method: 'POST',
    body: target,
    ifMatch: item.version,
  })
  return { item: res.data, changeSetId: res.changeSetId }
}

/** Replace one item in its day's cached detail. */
export function putItemInCache(qc: QueryClient, bookId: string, next: Item): void {
  qc.setQueryData<ItineraryDay>(keys.day(bookId, next.date), (old) =>
    old ? { ...old, items: old.items.map((i) => (i.id === next.id ? next : i)) } : old,
  )
}

/** Everything in the book can change with an item: days, checks, legs, bookings. */
function useRefreshBook(bookId: string) {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: keys.book(bookId) })
}

export function useCreateItem(bookId: string) {
  const refresh = useRefreshBook(bookId)
  return useMutation({ mutationFn: (body: ItemCreate) => createItem(bookId, body), onSuccess: refresh })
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
