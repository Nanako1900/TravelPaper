import { describe, expect, it, vi } from 'vitest'
import type { Attachment } from '@/api/types'
import { memoryVoucherStore } from './store'
import {
  indexFor,
  keepVouchers,
  keptFile,
  keptMeta,
  MAX_FILE_BYTES,
  MAX_TOTAL_BYTES,
  openableOffline,
  parseFileUrl,
  type KeepDeps,
} from './vouchers'

function att(id: string, over: Partial<Attachment> = {}): Attachment {
  return {
    id,
    book_id: 'b1',
    version: 1,
    role: 'voucher',
    mime: 'image/png',
    size: 1000,
    filename: `${id}.png`,
    urls: { content: `/api/v1/books/b1/attachments/${id}/content`, thumb: `/api/v1/books/b1/attachments/${id}/thumb` },
    ...over,
  } as Attachment
}

function setup(
  metas: Record<string, Attachment | null>,
  sizeOf = (url: string): number => (url.endsWith('thumb') ? 10 : 100),
) {
  const store = memoryVoucherStore()
  const fetchFile = vi.fn(async (url: string) => new Blob([new Uint8Array(sizeOf(url))]))
  const meta = vi.fn(async (id: string) => metas[id] ?? null)
  const deps = (over: Partial<KeepDeps> = {}): KeepDeps => ({
    store,
    owner: 'person-a',
    bookId: 'b1',
    bookings: [{ attachment_ids: Object.keys(metas) }],
    meta,
    fetchFile,
    ...over,
  })
  return { store, deps, fetchFile, meta }
}

describe('vouchers kept on this phone', () => {
  it('keeps the preview and the file of each booking voucher, for its owner only', async () => {
    const t = setup({ v1: att('v1') })
    const idx = await keepVouchers(t.deps())
    expect(idx.entries.v1).toMatchObject({ files: ['thumb', 'content'], bytes: 110, bookId: 'b1' })
    expect(await keptFile(t.store, 'person-a', 'v1', 'content')).not.toBeNull()
    expect(await keptMeta(t.store, 'person-a', 'v1')).toMatchObject({ id: 'v1' })
    expect(await keptFile(t.store, 'person-b', 'v1', 'content')).toBeNull()
    expect(await keptFile(t.store, null, 'v1', 'thumb')).toBeNull()
    expect(await keptMeta(t.store, 'person-b', 'v1')).toBeNull()
    expect(openableOffline(idx, 'person-a')).toEqual(new Set(['v1']))
    expect(openableOffline(idx, 'person-b')).toEqual(new Set())
  })

  it('never keeps what is not a voucher (receipts, 待整理, 配图) or what I may not see', async () => {
    const t = setup({
      r: att('r', { role: 'receipt' }),
      i: att('i', { role: 'inbox' }),
      p: att('p', { role: 'photo' }),
      gone: null,
    })
    const idx = await keepVouchers(t.deps())
    expect(idx.entries).toEqual({})
    expect(t.fetchFile).not.toHaveBeenCalled()
  })

  it('a PDF has no preview; a file over the per-file cap keeps only its preview', async () => {
    const t = setup({
      pdf: att('pdf', { mime: 'application/pdf' }),
      big: att('big', { size: MAX_FILE_BYTES + 1 }),
      bigPdf: att('bigPdf', { mime: 'application/pdf', size: MAX_FILE_BYTES + 1 }),
    })
    const idx = await keepVouchers(t.deps())
    expect(idx.entries.pdf!.files).toEqual(['content'])
    expect(idx.entries.big!.files).toEqual(['thumb'])
    expect(idx.entries.bigPdf!.files).toEqual([])
    // Already complete: not fetched again next time.
    t.fetchFile.mockClear()
    await keepVouchers(t.deps())
    expect(t.fetchFile).not.toHaveBeenCalled()
  })

  it('stays under the total cap: older books give way, the current one never', async () => {
    const half = Math.floor(MAX_TOTAL_BYTES / 2) + 1
    const t = setup({ old: att('old', { book_id: 'b0' }) }, (url) => (url.endsWith('thumb') ? 0 : half))
    let now = 1
    await keepVouchers(t.deps({ bookId: 'b0', now: () => now++ }))
    // Another book whose files would not fit next to the old one's.
    await keepVouchers(
      t.deps({ bookId: 'b1', bookings: [{ attachment_ids: ['new'] }], meta: async (id) => att(id), now: () => now++ }),
    )
    const idx = await t.store.index()
    expect(Object.keys(idx.entries)).toEqual(['new'])
    expect(Object.values(idx.entries).reduce((n, e) => n + e.bytes, 0)).toBeLessThanOrEqual(MAX_TOTAL_BYTES)
    // A file that cannot fit even alone next to the current book's is skipped, not forced in.
    await keepVouchers(
      t.deps({ bookId: 'b1', bookings: [{ attachment_ids: ['new', 'more'] }], meta: async (id) => att(id) }),
    )
    expect((await t.store.index()).entries.more?.files ?? []).not.toContain('content')
  })

  it('deletes a voucher that is no longer on any booking of its book', async () => {
    const t = setup({ v1: att('v1'), v2: att('v2') })
    await keepVouchers(t.deps())
    await keepVouchers(t.deps({ bookings: [{ attachment_ids: ['v2'] }] }))
    const idx = await t.store.index()
    expect(Object.keys(idx.entries)).toEqual(['v2'])
    expect(t.store.files.has('v1/content')).toBe(false)
  })

  it('wipes everything when someone else is logged in, before keeping anything for them', async () => {
    const t = setup({ v1: att('v1') })
    await keepVouchers(t.deps())
    const idx = await indexFor(t.store, 'person-b')
    expect(idx).toEqual({ owner: 'person-b', entries: {}, books: {} })
    expect(t.store.files.size).toBe(0)
    await keepVouchers(t.deps())
    expect(await indexFor(t.store, null)).toEqual({ owner: null, entries: {}, books: {} })
    expect(t.store.files.size).toBe(0)
  })

  it('reads the attachment id and kind from a file address', () => {
    expect(parseFileUrl('/api/v1/books/b1/attachments/a%201/thumb')).toEqual({ id: 'a 1', kind: 'thumb' })
    expect(parseFileUrl('http://x/api/v1/books/b/attachments/z/content?x=1')).toEqual({ id: 'z', kind: 'content' })
    expect(parseFileUrl('/api/v1/public/books/t/photos/p')).toBeNull()
  })
})
