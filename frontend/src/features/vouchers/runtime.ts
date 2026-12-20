import type { QueryClient } from '@tanstack/react-query'
import { fetchAttachmentFile, setLocalAttachments } from '@/api/attachments'
import { getJson } from '@/api/client'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import type { Attachment, Booking, DayDetail, Me } from '@/api/types'
import { cacheVoucherStore, emptyIndex, type VoucherIndex, type VoucherStore } from './store'
import { keepVouchers, keptFile, keptMeta, parseFileUrl } from './vouchers'

let shared: VoucherStore | null | undefined
let index: VoucherIndex = emptyIndex()
const listeners = new Set<() => void>()

/** This browser's voucher store (null: none). Tests swap in a memory store. */
export function voucherStore(): VoucherStore | null {
  if (shared === undefined) shared = cacheVoucherStore()
  return shared
}

export function setVoucherStore(store: VoucherStore | null | undefined): void {
  shared = store
  index = emptyIndex()
}

/** The index as last read, for the 「已存到手机」 mark. */
export function voucherIndex(): VoucherIndex {
  return index
}

export function onVouchersChange(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

function publish(next: VoucherIndex): void {
  index = next
  listeners.forEach((l) => l())
}

const ownerIn = (client: QueryClient) => client.getQueryData<Me | null>(keys.me)?.id ?? null

/** The items of every day of the book already in the cache (the warm-up reads them all first). */
function cachedItems(client: QueryClient, bookId: string): Pick<Booking, 'attachment_ids'>[] {
  return client
    .getQueriesData<DayDetail>({ queryKey: [...keys.book(bookId), 'day'] })
    .flatMap(([, day]) => day?.items ?? [])
}

/**
 * Keep the vouchers of one book's bookings and itinerary items (a ticket
 * screenshot filed on the item itself) on this phone (called by the book
 * warm-up, app/warmBook.ts, when online). Failures are silent: the next
 * warm-up continues where this one stopped.
 */
export async function keepBookVouchers(client: QueryClient, bookId: string): Promise<void> {
  const store = voucherStore()
  const owner = ownerIn(client)
  const booked = client.getQueryData<{ items: Booking[] }>(keys.bookings(bookId))?.items
  if (!store || !owner || !booked) return
  const bookings = [...booked, ...cachedItems(client, bookId)]
  const meta = async (id: string) => {
    try {
      return await getJson<Attachment>(`/books/${encodeURIComponent(bookId)}/attachments/${encodeURIComponent(id)}`)
    } catch (err) {
      if (isApiError(err) && (err.code === 'not_found' || err.code === 'forbidden')) return null
      throw err
    }
  }
  try {
    publish(await keepVouchers({ store, owner, bookId, bookings, meta, fetchFile: (url) => fetchAttachmentFile(url) }))
  } catch {
    publish(await store.index().catch(() => emptyIndex()))
  }
}

/**
 * Start serving kept vouchers to the attachment queries (api/attachments),
 * only to the person they were kept for, and wipe them the moment someone
 * else — or nobody — is logged in.
 */
export function startVouchers(client: QueryClient): () => void {
  const store = voucherStore()
  if (!store) return () => undefined
  setLocalAttachments({
    file: (url) => {
      const f = parseFileUrl(url)
      return f ? keptFile(store, ownerIn(client), f.id, f.kind) : Promise.resolve(null)
    },
    meta: (_bookId, id) => keptMeta(store, ownerIn(client), id),
  })
  void store
    .index()
    .then(publish)
    .catch(() => undefined)
  // Pictures asked for before this ran (a cold start offline) try again, now with the kept copies.
  void client.invalidateQueries({ predicate: (q) => q.queryKey[0] === 'book' && q.queryKey[2] === 'attachments' })
  let owner = ownerIn(client)
  const stop = client.getQueryCache().subscribe((e) => {
    if (e.type !== 'updated' || e.action.type !== 'success') return
    if (e.query.queryKey.length !== 1 || e.query.queryKey[0] !== 'me') return
    const next = ownerIn(client)
    if (next === owner) return
    const before = owner
    owner = next
    if (before !== null || next === null) void store.clear().then(() => publish(emptyIndex(next)))
  })
  return () => {
    stop()
    setLocalAttachments(null)
  }
}
