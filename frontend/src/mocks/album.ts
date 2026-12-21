/**
 * The 图册 rules the mock shares between its handlers (api.md 共享图册):
 * what a person sees, the list order and filters, content sniffing, and the
 * counters of the summary.
 */
import type { AlbumMime, AlbumPhoto, AlbumSummary } from '@/api/album.types'
import { db } from './db'
import { ALBUM_MAX_FILE_BYTES, ALBUM_QUOTA_BYTES, type StoredAlbumPhoto } from './fixtures/sampleAlbum'

/** Each person may hold at most 50 unfinished registrations per book (api.md upload_reservation_limit). */
export const MAX_PENDING = 50
export const MAX_RESERVED_BYTES = 2_000_000_000

/** api.md: unknown content is kept only with one of these extensions. */
export const ALLOWED_EXTENSIONS = new Set(
  'jpg jpeg jpe png gif webp tif tiff heic heif avif jxl bmp dng raw cr2 cr3 nef nrw arw orf raf rw2 pef srw crw 3fr iiq erf mrw x3f sr2 kdc'.split(
    ' ',
  ),
)
const VIDEO_EXT = /\.(mov|mp4|m4v|avi|mkv|webm|3gp|mts)$/i

/** The photo as the API shows it: no hue, no flags. */
export function viewPhoto(p: StoredAlbumPhoto): AlbumPhoto {
  const { hue: _hue, stuck: _stuck, ...out } = p
  void _hue
  void _stuck
  return out
}

export function photosOf(bookId: string): StoredAlbumPhoto[] {
  return db.albumPhotos.filter((p) => p.book_id === bookId)
}

/** Uploading and deleted photos are only their uploader's; everyone sees the ready ones. */
export function visiblePhoto(bookId: string, id: string, me: string): StoredAlbumPhoto | undefined {
  const p = db.albumPhotos.find((x) => x.book_id === bookId && x.id === id)
  if (!p) return undefined
  if (p.state !== 'ready' && p.uploaded_by_member_id !== me) return undefined
  return p
}

const nullsLast = (a: string | null, b: string | null) =>
  a === b ? 0 : a === null ? 1 : b === null ? -1 : a.localeCompare(b)

/** By date, taken, registered, id; empty values last. */
export function sortPhotos(list: StoredAlbumPhoto[]): StoredAlbumPhoto[] {
  return [...list].sort(
    (a, b) =>
      nullsLast(a.date, b.date) ||
      nullsLast(a.taken_at, b.taken_at) ||
      a.created_at.localeCompare(b.created_at) ||
      a.id.localeCompare(b.id),
  )
}

export interface ListFilter {
  date: string | null
  item: string | null
  member: string | null
  unsorted: boolean
  withoutItem: boolean
}

/** The filters as the backend checks them; null when they conflict (400). */
export function readFilter(q: URLSearchParams): ListFilter | null {
  const f: ListFilter = {
    date: q.get('date'),
    item: q.get('item_id'),
    member: q.get('member_id'),
    unsorted: q.get('unsorted') === 'true',
    withoutItem: q.get('without_item') === 'true',
  }
  if (f.unsorted && (f.date || f.item)) return null
  if (f.withoutItem && (!f.date || f.item || f.unsorted)) return null
  if (f.date && !/^\d{4}-\d{2}-\d{2}$/.test(f.date)) return null
  return f
}

export function matches(p: StoredAlbumPhoto, f: ListFilter): boolean {
  if (f.date && p.date !== f.date) return false
  if (f.item && p.item_id !== f.item) return false
  if (f.member && p.uploaded_by_member_id !== f.member) return false
  if (f.unsorted && (p.date !== null || p.item_id !== null)) return false
  if (f.withoutItem && p.item_id !== null) return false
  return true
}

export function summaryOf(bookId: string): AlbumSummary {
  const all = photosOf(bookId)
  const ready = all.filter((p) => p.state === 'ready')
  const count = <K extends string>(key: (p: StoredAlbumPhoto) => K | null) => {
    const m = new Map<K, number>()
    for (const p of ready) {
      const k = key(p)
      if (k !== null) m.set(k, (m.get(k) ?? 0) + 1)
    }
    return [...m.entries()]
  }
  return {
    total: ready.length,
    unsorted: ready.filter((p) => p.date === null && p.item_id === null).length,
    by_date: count((p) => p.date)
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([date, n]) => ({ date, count: n })),
    by_item: count((p) => p.item_id).map(([item_id, n]) => ({ item_id, count: n })),
    by_member: count((p) => p.uploaded_by_member_id).map(([member_id, n]) => ({ member_id, count: n })),
    // Registered bytes, unfinished and restorable ones included.
    used_bytes: all.reduce((s, p) => s + p.size, 0),
    quota_bytes: ALBUM_QUOTA_BYTES,
    max_file_bytes: ALBUM_MAX_FILE_BYTES,
  }
}

const startsWith = (b: Uint8Array, sig: number[], at = 0) => sig.every((x, i) => b[at + i] === x)
const ascii = (b: Uint8Array, at: number, n: number) => String.fromCharCode(...b.subarray(at, at + n))

/** By content, like the server; 'video' for a video; null when unknown. */
export function sniff(bytes: Uint8Array, filename: string): AlbumMime | 'video' | null {
  if (startsWith(bytes, [0xff, 0xd8, 0xff])) return 'image/jpeg'
  if (startsWith(bytes, [0x89, 0x50, 0x4e, 0x47])) return 'image/png'
  if (ascii(bytes, 0, 4) === 'GIF8') return 'image/gif'
  if (ascii(bytes, 0, 4) === 'RIFF' && ascii(bytes, 8, 4) === 'WEBP') return 'image/webp'
  if (ascii(bytes, 4, 4) === 'ftyp') {
    const brand = ascii(bytes, 8, 4)
    if (['heic', 'heix', 'heim', 'heis'].includes(brand)) return 'image/heic'
    if (['mif1', 'msf1', 'heif'].includes(brand)) return 'image/heif'
    return 'video'
  }
  if (startsWith(bytes, [0x49, 0x49, 0x2a, 0]) || startsWith(bytes, [0x4d, 0x4d, 0, 0x2a]))
    return /\.dng$/i.test(filename) ? 'image/x-adobe-dng' : 'image/tiff'
  return null
}

export function extensionAllowed(filename: string): boolean {
  const m = /\.([^.]+)$/.exec(filename)
  return Boolean(m && ALLOWED_EXTENSIONS.has(m[1]!.toLowerCase()))
}

export function looksLikeVideo(filename: string, declared: string | undefined): boolean {
  return VIDEO_EXT.test(filename) || Boolean(declared?.toLowerCase().startsWith('video/'))
}

/** Pictures the "server" can make a preview of by itself (in the mock: shows the bytes as they are). */
export const SERVER_DECODES = new Set<AlbumMime>(['image/jpeg', 'image/png', 'image/webp', 'image/gif'])

export async function sha256Hex(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes as Uint8Array<ArrayBuffer>)
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('')
}

/** api.md AlbumRegister filename: no path, control or format characters, not "." or "..". */
export function validFilename(name: unknown): name is string {
  return (
    typeof name === 'string' &&
    name.length >= 1 &&
    name.length <= 255 &&
    name !== '.' &&
    name !== '..' &&
    ![...name].some((c) => {
      const n = c.codePointAt(0)!
      return c === '/' || c === '\\' || n < 0x20 || (n >= 0x7f && n <= 0x9f)
    }) &&
    !/\p{Cf}/u.test(name)
  )
}
