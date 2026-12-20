import type { Attachment, Booking } from '@/api/types'
import { emptyIndex, type VoucherEntry, type VoucherFileKind, type VoucherIndex, type VoucherStore } from './store'

/**
 * Which vouchers are kept, and the rules around them (README "Offline"):
 *
 * - only vouchers (`role: voucher`) of the bookings of a book I opened; never
 *   my 待整理, receipts, 配图, or anything from a public page;
 * - the preview always; the file itself (the full picture or the PDF) when it
 *   is at most `MAX_FILE_BYTES` and everything kept stays under `MAX_TOTAL_BYTES`
 *   — books not opened for longest give way first, the current one never;
 * - they belong to the person who fetched them: when someone else (or nobody)
 *   is logged in, everything is wiped before anything is read;
 * - a voucher that is no longer on any booking of its book is deleted.
 */
export const MAX_FILE_BYTES = 8 * 1024 * 1024
export const MAX_TOTAL_BYTES = 60 * 1024 * 1024

export interface KeepDeps {
  store: VoucherStore
  owner: string
  bookId: string
  bookings: readonly Pick<Booking, 'attachment_ids'>[]
  /** GET …/attachments/{id}; null when it is gone or not mine to see. */
  meta: (id: string) => Promise<Attachment | null>
  /** The bytes behind an authenticated `/thumb` or `/content` URL. */
  fetchFile: (url: string) => Promise<Blob>
  now?: () => number
}

const isPdf = (mime: string) => mime === 'application/pdf'
const totalOf = (idx: VoucherIndex) => Object.values(idx.entries).reduce((n, e) => n + e.bytes, 0)

/** The index for `owner`: anyone else's files are deleted first. */
export async function indexFor(store: VoucherStore, owner: string | null): Promise<VoucherIndex> {
  const idx = await store.index()
  if (owner && idx.owner === owner) return idx
  await store.clear()
  const fresh = emptyIndex(owner)
  if (owner) await store.setIndex(fresh)
  return fresh
}

async function drop(store: VoucherStore, idx: VoucherIndex, id: string): Promise<void> {
  await store.removeFiles(id)
  delete idx.entries[id]
}

/** Make room for `bytes` more, from the books opened longest ago (never `keepBook`). */
async function makeRoom(store: VoucherStore, idx: VoucherIndex, bytes: number, keepBook: string): Promise<boolean> {
  const older = Object.entries(idx.books)
    .filter(([b]) => b !== keepBook)
    .sort((a, b) => a[1] - b[1])
  for (const [book] of older) {
    if (totalOf(idx) + bytes <= MAX_TOTAL_BYTES) break
    for (const e of Object.values(idx.entries)) if (e.bookId === book) await drop(store, idx, e.id)
    delete idx.books[book]
  }
  return totalOf(idx) + bytes <= MAX_TOTAL_BYTES
}

async function keepOne(deps: KeepDeps, idx: VoucherIndex, id: string): Promise<void> {
  const meta = await deps.meta(id)
  if (!meta || meta.role !== 'voucher') return
  const had = idx.entries[id]
  const entry: VoucherEntry = had ? { ...had, meta } : { id, bookId: deps.bookId, meta, files: [], bytes: 0 }
  const keep = async (kind: VoucherFileKind, url: string) => {
    if (entry.files.includes(kind)) return
    const blob = await deps.fetchFile(url)
    if (!(await makeRoom(deps.store, idx, blob.size, deps.bookId))) return
    await deps.store.putFile(id, kind, blob)
    entry.files.push(kind)
    entry.bytes += blob.size
    idx.entries[id] = entry
  }
  // A PDF has no picture preview: its tile is drawn from its name.
  if (!isPdf(meta.mime)) await keep('thumb', meta.urls.thumb)
  if (meta.size <= MAX_FILE_BYTES) await keep('content', meta.urls.content)
  idx.entries[id] = entry
}

/**
 * Bring the kept vouchers of one book up to date with its bookings. Already
 * kept files are not fetched again (an attachment's bytes never change).
 * Stops quietly at the first failure (the next warm-up continues).
 */
export async function keepVouchers(deps: KeepDeps): Promise<VoucherIndex> {
  const idx = await indexFor(deps.store, deps.owner)
  const wanted = new Set(deps.bookings.flatMap((b) => b.attachment_ids ?? []))
  for (const e of Object.values(idx.entries))
    if (e.bookId === deps.bookId && !wanted.has(e.id)) await drop(deps.store, idx, e.id)
  idx.books[deps.bookId] = (deps.now ?? Date.now)()
  try {
    for (const id of wanted) {
      const have = idx.entries[id]
      const complete = have && (have.files.includes('content') || have.meta.size > MAX_FILE_BYTES)
      if (!complete) await keepOne(deps, idx, id)
    }
  } finally {
    await deps.store.setIndex(idx)
  }
  return idx
}

/** A kept file, only for the person it was kept for. */
export async function keptFile(
  store: VoucherStore,
  owner: string | null,
  id: string,
  kind: VoucherFileKind,
): Promise<Blob | null> {
  if (!owner) return null
  const idx = await store.index()
  if (idx.owner !== owner || !idx.entries[id]?.files.includes(kind)) return null
  return store.file(id, kind)
}

/** A kept voucher's description, only for the person it was kept for. */
export async function keptMeta(store: VoucherStore, owner: string | null, id: string): Promise<Attachment | null> {
  if (!owner) return null
  const idx = await store.index()
  return idx.owner === owner ? (idx.entries[id]?.meta ?? null) : null
}

/** Ids whose full file opens offline (the 「已存到手机」 mark). */
export function openableOffline(idx: VoucherIndex, owner: string | null): Set<string> {
  if (!owner || idx.owner !== owner) return new Set()
  return new Set(
    Object.values(idx.entries)
      .filter((e) => e.files.includes('content'))
      .map((e) => e.id),
  )
}

/** `/api/v1/books/b/attachments/{id}/thumb` → `{ id, kind }`. */
export function parseFileUrl(url: string): { id: string; kind: VoucherFileKind } | null {
  const m = /\/attachments\/([^/?#]+)\/(thumb|content)(?:[?#]|$)/.exec(url)
  return m ? { id: decodeURIComponent(m[1]!), kind: m[2] as VoucherFileKind } : null
}
