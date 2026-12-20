import type { Attachment } from '@/api/types'

/**
 * Booking vouchers kept on this phone so they open at a counter without a
 * signal (README "Offline"). Files live in Cache Storage (`tp-vouchers`),
 * which iOS Safari keeps Blobs in reliably; one index (who they belong to,
 * which book, how big) sits next to them. The service worker never reads or
 * clears this cache: only this module does.
 */

export type VoucherFileKind = 'thumb' | 'content'

export interface VoucherEntry {
  id: string
  bookId: string
  /** The attachment as the server last described it, so its tile and viewer work offline. */
  meta: Attachment
  files: VoucherFileKind[]
  /** Bytes kept for this voucher (both files). */
  bytes: number
}

export interface VoucherIndex {
  /** The person these files were fetched for. Any other person: everything is wiped first. */
  owner: string | null
  entries: Record<string, VoucherEntry>
  /** When each book's vouchers were last brought up to date (oldest go first when space runs out). */
  books: Record<string, number>
}

export interface VoucherStore {
  index(): Promise<VoucherIndex>
  setIndex(index: VoucherIndex): Promise<void>
  file(id: string, kind: VoucherFileKind): Promise<Blob | null>
  putFile(id: string, kind: VoucherFileKind, blob: Blob): Promise<void>
  removeFiles(id: string): Promise<void>
  /** Everything, index included. */
  clear(): Promise<void>
}

export const emptyIndex = (owner: string | null = null): VoucherIndex => ({ owner, entries: {}, books: {} })

export function memoryVoucherStore(): VoucherStore & { files: Map<string, Blob> } {
  let idx = emptyIndex()
  const files = new Map<string, Blob>()
  return {
    files,
    index: () => Promise.resolve(structuredClone(idx)),
    setIndex: (next) => {
      idx = structuredClone(next)
      return Promise.resolve()
    },
    file: (id, kind) => Promise.resolve(files.get(`${id}/${kind}`) ?? null),
    putFile: (id, kind, blob) => {
      files.set(`${id}/${kind}`, blob)
      return Promise.resolve()
    },
    removeFiles: (id) => {
      files.delete(`${id}/thumb`)
      files.delete(`${id}/content`)
      return Promise.resolve()
    },
    clear: () => {
      idx = emptyIndex()
      files.clear()
      return Promise.resolve()
    },
  }
}

const CACHE = 'tp-vouchers'
/** Never requested over the network: only keys inside the cache. */
const fileKey = (id: string, kind: VoucherFileKind) => `/__tp-vouchers/${encodeURIComponent(id)}/${kind}`
const INDEX_KEY = '/__tp-vouchers/index'

function isIndex(v: unknown): v is VoucherIndex {
  return Boolean(v && typeof v === 'object' && 'entries' in v && 'books' in v)
}

/** Cache Storage, or null where there is none (then vouchers are simply not kept). */
export function cacheVoucherStore(): VoucherStore | null {
  if (typeof caches === 'undefined') return null
  const open = () => caches.open(CACHE)
  return {
    async index() {
      const res = await (await open()).match(INDEX_KEY)
      const v: unknown = res ? await res.json().catch(() => null) : null
      return isIndex(v) ? v : emptyIndex()
    },
    async setIndex(next) {
      await (
        await open()
      ).put(INDEX_KEY, new Response(JSON.stringify(next), { headers: { 'Content-Type': 'application/json' } }))
    },
    async file(id, kind) {
      const res = await (await open()).match(fileKey(id, kind))
      return res ? res.blob() : null
    },
    async putFile(id, kind, blob) {
      await (await open()).put(fileKey(id, kind), new Response(blob, { headers: { 'Content-Type': blob.type } }))
    },
    async removeFiles(id) {
      const c = await open()
      await Promise.all([c.delete(fileKey(id, 'thumb')), c.delete(fileKey(id, 'content'))])
    },
    async clear() {
      await caches.delete(CACHE)
    },
  }
}
