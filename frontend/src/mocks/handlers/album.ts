import { delay, HttpResponse, http } from 'msw'
import {
  extensionAllowed,
  looksLikeVideo,
  matches,
  MAX_PENDING,
  MAX_RESERVED_BYTES,
  photosOf,
  readFilter,
  SERVER_DECODES,
  sha256Hex,
  sniff,
  sortPhotos,
  summaryOf,
  validFilename,
  viewPhoto,
  visiblePhoto,
} from '../album'
import { db } from '../db'
import { albumPictureSvg, type StoredAlbumPhoto } from '../fixtures/sampleAlbum'
import { api, apiError, guardBook, guardSession, guardWrite, ifMatch, latency, paginate, readBody } from '../http'
import { newId } from '../ids'

const A = '/books/:bookId/album'
const P = `${A}/photos/:id`

function readable(bookId: unknown) {
  const blocked = guardSession()
  if (blocked) return { error: blocked }
  return guardBook(String(bookId))
}

function writable(request: Request, bookId: unknown) {
  const blocked = guardWrite(request)
  if (blocked) return { error: blocked }
  return guardBook(String(bookId), true)
}

/** Seen from inside the dev server only: uploads take a moment, so the queue can be watched. */
const slowUpload = () => (import.meta.env.MODE === 'test' ? Promise.resolve() : delay(1200))

const touch = (p: StoredAlbumPhoto, me: string, patch: Partial<StoredAlbumPhoto>) => {
  Object.assign(p, patch, { version: p.version + 1, updated_at: new Date().toISOString(), updated_by_member_id: me })
}

/** The day an item is on, or undefined when it is not in this book. */
function itemDate(bookId: string, itemId: string): string | undefined {
  return db.items.find((i) => i.book_id === bookId && i.id === itemId)?.date
}

function versionCheck(request: Request, p: StoredAlbumPhoto): Response | null {
  const v = ifMatch(request)
  if (v === null) return apiError('invalid_request', { fields: ['If-Match'] })
  if (v !== p.version) return apiError('version_conflict', { current: viewPhoto(p) })
  return null
}

const bytesOf = async (request: Request) => new Uint8Array(await request.arrayBuffer())

const reads = [
  http.get(api(A), async ({ params }) => {
    await latency()
    const g = readable(params.bookId)
    if ('error' in g) return g.error
    return HttpResponse.json(summaryOf(g.book.id))
  }),

  http.get(api(`${A}/activity`), async ({ params }) => {
    const g = readable(params.bookId)
    if ('error' in g) return g.error
    return HttpResponse.json({ items: [], next_cursor: null })
  }),

  http.get(api(`${A}/photos`), async ({ request, params }) => {
    await latency()
    const g = readable(params.bookId)
    if ('error' in g) return g.error
    const q = new URL(request.url).searchParams
    const filter = readFilter(q)
    const stateParam = q.get('state')
    if (!filter || (stateParam && q.get('deleted') !== null)) return apiError('invalid_request', { fields: ['filter'] })
    const state = stateParam ?? (q.get('deleted') === 'true' ? 'deleted' : 'ready')
    if (!['ready', 'uploading', 'deleted'].includes(state)) return apiError('invalid_request', { fields: ['state'] })
    const list = sortPhotos(
      photosOf(g.book.id).filter(
        (p) => p.state === state && (state === 'ready' || p.uploaded_by_member_id === g.book.me) && matches(p, filter),
      ),
    ).map(viewPhoto)
    return paginate(request, list, (p) => p.id)
  }),

  http.get(api(P), ({ params }) => {
    const g = readable(params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    return p ? HttpResponse.json(viewPhoto(p)) : apiError('not_found')
  }),

  ...(['thumb', 'preview'] as const).map((kind) =>
    http.get(api(`${P}/${kind}`), ({ params }) => {
      const g = readable(params.bookId)
      if ('error' in g) return g.error
      const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
      if (!p || p.state !== 'ready' || p.preview !== 'ready') return apiError('not_found')
      const stored = db.albumFiles.get(p.id)?.preview
      const body = stored ?? { bytes: albumPictureSvg(p, kind === 'thumb' ? 400 : 2048), type: 'image/svg+xml' }
      return new HttpResponse(body.bytes as Uint8Array<ArrayBuffer>, {
        headers: {
          'Content-Type': body.type,
          'Cache-Control': 'private, max-age=31536000, immutable',
          ETag: `"${p.id}-${kind}"`,
          Vary: 'Cookie, Authorization',
        },
      })
    }),
  ),

  http.get(api(`${P}/original`), ({ params }) => {
    const g = readable(params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.state !== 'ready') return apiError('not_found')
    const bytes = db.albumFiles.get(p.id)?.original ?? albumPictureSvg(p, 2048)
    return new HttpResponse(bytes as Uint8Array<ArrayBuffer>, {
      headers: {
        'Content-Type': 'application/octet-stream',
        'Content-Disposition': `attachment; filename*=UTF-8''${encodeURIComponent(p.filename)}`,
        'Cache-Control': 'private, no-store',
        'Accept-Ranges': 'bytes',
      },
    })
  }),
]

const upload = [
  http.post(api(`${A}/photos`), async ({ request, params }) => {
    await latency()
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const me = g.book.me
    const b = await readBody(request)
    const size = b.size
    const sha = b.sha256
    if (!validFilename(b.filename) || typeof size !== 'number' || !Number.isInteger(size) || size < 1)
      return apiError('invalid_request', { fields: ['filename'] })
    if (typeof sha !== 'string' || !/^[0-9a-f]{64}$/.test(sha))
      return apiError('invalid_request', { fields: ['sha256'] })
    if ((b.width === undefined) !== (b.height === undefined)) return apiError('invalid_request', { fields: ['width'] })
    const existing = photosOf(g.book.id).find((p) => p.uploaded_by_member_id === me && p.sha256 === sha)
    if (existing) return HttpResponse.json(viewPhoto(existing), { status: 200 })
    if (looksLikeVideo(b.filename, typeof b.declared_mime === 'string' ? b.declared_mime : undefined))
      return apiError('video_not_supported')
    const summary = summaryOf(g.book.id)
    if (size > summary.max_file_bytes)
      return apiError('payload_too_large', { size, limit_bytes: summary.max_file_bytes })
    if (summary.used_bytes + size > summary.quota_bytes)
      return apiError('album_full', { used_bytes: summary.used_bytes, limit_bytes: summary.quota_bytes })
    const pending = photosOf(g.book.id).filter((p) => p.state === 'uploading' && p.uploaded_by_member_id === me)
    if (pending.length >= MAX_PENDING || pending.reduce((s, p) => s + p.size, size) > MAX_RESERVED_BYTES)
      return apiError('upload_reservation_limit')
    let date = typeof b.date === 'string' ? b.date : null
    const itemId = typeof b.item_id === 'string' ? b.item_id : null
    if (itemId) {
      const d = itemDate(g.book.id, itemId)
      if (!d || (date && date !== d)) return apiError('invalid_request', { fields: ['item_id'] })
      date = d
    }
    const takenAt = typeof b.taken_at === 'string' ? b.taken_at : null
    const now = new Date().toISOString()
    const photo: StoredAlbumPhoto = {
      id: newId(),
      book_id: g.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: me,
      uploaded_by_member_id: me,
      needs_client_preview: !/\.(jpe?g|png|webp|gif)$/i.test(b.filename),
      filename: b.filename,
      size,
      sha256: sha,
      mime: 'application/octet-stream',
      taken_at: takenAt,
      taken_at_source: takenAt ? 'client' : 'none',
      date,
      item_id: itemId,
      width: typeof b.width === 'number' ? b.width : null,
      height: typeof b.height === 'number' ? b.height : null,
      preview: 'pending',
      state: 'uploading',
      deleted_at: null,
    }
    db.albumPhotos.push(photo)
    return HttpResponse.json(viewPhoto(photo), { status: 201 })
  }),

  http.put(api(`${P}/content`), async ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.uploaded_by_member_id !== g.book.me || p.state === 'deleted') return apiError('not_found')
    const bytes = await bytesOf(request)
    await slowUpload()
    if (db.albumFiles.get(p.id)?.original) return new HttpResponse(null, { status: 204 })
    if (bytes.length !== p.size || (await sha256Hex(bytes)) !== p.sha256) return apiError('checksum_mismatch')
    const kind = sniff(bytes, p.filename)
    if (kind === 'video') return apiError('video_not_supported')
    if (!kind && !extensionAllowed(p.filename)) return apiError('unsupported_album_file')
    db.albumFiles.set(p.id, { ...db.albumFiles.get(p.id), original: bytes })
    p.mime = kind ?? 'application/octet-stream'
    return new HttpResponse(null, { status: 204 })
  }),

  http.put(api(`${P}/preview`), async ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.uploaded_by_member_id !== g.book.me || p.state === 'deleted') return apiError('not_found')
    const bytes = await bytesOf(request)
    if (p.preview === 'ready') return new HttpResponse(null, { status: 204 })
    if (bytes.length > 8 * 1024 * 1024) return apiError('payload_too_large', { fields: ['body'] })
    if (sniff(bytes, 'x.jpg') !== 'image/jpeg') return apiError('invalid_request', { fields: ['body'] })
    const files = db.albumFiles.get(p.id) ?? {}
    if (!files.preview) db.albumFiles.set(p.id, { ...files, preview: { bytes, type: 'image/jpeg' } })
    if (p.state === 'ready' && p.preview === 'none') p.preview = 'pending'
    if (p.state === 'ready') settlePreview(p)
    return new HttpResponse(null, { status: 204 })
  }),

  http.post(api(`${P}/complete`), async ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.uploaded_by_member_id !== g.book.me || p.state === 'deleted') return apiError('not_found')
    if (p.state === 'ready') return HttpResponse.json(viewPhoto(p))
    if (!db.albumFiles.get(p.id)?.original) return apiError('checksum_mismatch')
    touch(p, g.book.me, { state: 'ready', preview: 'pending' })
    settlePreview(p)
    return HttpResponse.json(viewPhoto(p))
  }),
]

/**
 * The "server" makes the preview in the background: from the original when
 * it can, else from the client's JPEG, else none. In tests at once, in the
 * dev server after a moment (so 生成中 can be seen).
 */
function settlePreview(p: StoredAlbumPhoto): void {
  const finish = () => {
    if (p.preview !== 'pending' || p.state !== 'ready') return
    const files = db.albumFiles.get(p.id) ?? {}
    if (!files.preview && files.original && SERVER_DECODES.has(p.mime)) {
      db.albumFiles.set(p.id, { ...files, preview: { bytes: files.original, type: p.mime } })
      p.preview = 'ready'
    } else p.preview = files.preview ? 'ready' : 'none'
    p.needs_client_preview = p.preview === 'none'
  }
  if (import.meta.env.MODE === 'test') finish()
  else setTimeout(finish, 2500)
}

function destinationOf(
  bookId: string,
  b: Record<string, unknown>,
): { date: string | null; item_id: string | null } | null {
  if (!('date' in b) && !('item_id' in b)) return null
  const item = b.item_id
  const date = b.date
  if (typeof item === 'string') {
    const d = itemDate(bookId, item)
    if (!d || (typeof date === 'string' && date !== d)) return null
    return { date: d, item_id: item }
  }
  if (date !== undefined && date !== null && typeof date !== 'string') return null
  return { date: (date as string | null | undefined) ?? null, item_id: null }
}

/** A batch: every photo checked first, nothing changed when one fails (api.md 原子提交). */
async function batch(
  request: Request,
  bookIdParam: unknown,
  check: (p: StoredAlbumPhoto | undefined, me: string) => boolean,
  apply: (p: StoredAlbumPhoto, me: string, body: Record<string, unknown>) => void,
  needsDestination = false,
) {
  const g = writable(request, bookIdParam)
  if ('error' in g) return g.error
  const b = await readBody(request)
  const refs = Array.isArray(b.photos) ? (b.photos as { id?: unknown; version?: unknown }[]) : []
  const ids = refs.map((r) => String(r.id))
  if (refs.length < 1 || refs.length > 200 || new Set(ids).size !== ids.length)
    return apiError('invalid_request', { fields: ['photos'] })
  if (needsDestination && !destinationOf(g.book.id, (b.destination ?? {}) as Record<string, unknown>))
    return apiError('invalid_request', { fields: ['destination'] })
  const photos = refs.map((r) => db.albumPhotos.find((p) => p.book_id === g.book.id && p.id === String(r.id)))
  for (const [i, p] of photos.entries()) {
    if (!check(p, g.book.me)) return apiError('not_found')
    if (p!.version !== refs[i]!.version) return apiError('version_conflict', { current: viewPhoto(p!) })
  }
  photos.forEach((p) => apply(p!, g.book.me, b))
  return HttpResponse.json({ items: photos.map((p) => viewPhoto(p!)) })
}

const organise = [
  http.post(api(`${A}/photos/move`), ({ request, params }) =>
    batch(
      request,
      params.bookId,
      (p) => p?.state === 'ready',
      (p, me, b) => touch(p, me, destinationOf(p.book_id, b.destination as Record<string, unknown>)!),
      true,
    ),
  ),
  http.post(api(`${A}/photos/delete`), ({ request, params }) =>
    batch(
      request,
      params.bookId,
      (p, me) => p?.state === 'ready' && p.uploaded_by_member_id === me,
      (p, me) => touch(p, me, { state: 'deleted', deleted_at: new Date().toISOString() }),
    ),
  ),
  http.post(api(`${A}/photos/restore`), ({ request, params }) =>
    batch(
      request,
      params.bookId,
      (p, me) => p?.state === 'deleted' && p.uploaded_by_member_id === me,
      (p, me) => touch(p, me, { state: 'ready', deleted_at: null }),
    ),
  ),

  http.patch(api(P), async ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.state !== 'ready') return apiError('not_found')
    const bad = versionCheck(request, p)
    if (bad) return bad
    const dest = destinationOf(g.book.id, await readBody(request))
    if (!dest) return apiError('invalid_request', { fields: ['destination'] })
    touch(p, g.book.me, dest)
    return HttpResponse.json(viewPhoto(p))
  }),

  http.delete(api(P), ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.uploaded_by_member_id !== g.book.me || p.state === 'deleted') return apiError('not_found')
    const bad = versionCheck(request, p)
    if (bad) return bad
    if (p.state === 'uploading') {
      db.albumPhotos = db.albumPhotos.filter((x) => x !== p)
      db.albumFiles.delete(p.id)
      return new HttpResponse(null, { status: 204 })
    }
    touch(p, g.book.me, { state: 'deleted', deleted_at: new Date().toISOString() })
    return HttpResponse.json(viewPhoto(p))
  }),

  http.post(api(`${P}/restore`), ({ request, params }) => {
    const g = writable(request, params.bookId)
    if ('error' in g) return g.error
    const p = visiblePhoto(g.book.id, String(params.id), g.book.me)
    if (!p || p.state !== 'deleted' || p.uploaded_by_member_id !== g.book.me) return apiError('not_found')
    const bad = versionCheck(request, p)
    if (bad) return bad
    touch(p, g.book.me, { state: 'ready', deleted_at: null })
    return HttpResponse.json(viewPhoto(p))
  }),
]

/** An empty ZIP (just the end record): enough to see the browser download it. */
const EMPTY_ZIP = new Uint8Array([0x50, 0x4b, 0x05, 0x06, ...new Array<number>(18).fill(0)])

function zipAnswer(request: Request, bookIdParam: unknown, consume: boolean): Response {
  const g = readable(bookIdParam)
  if ('error' in g) return g.error
  const q = new URL(request.url).searchParams
  const selection = q.get('selection')
  const filter = readFilter(q)
  if (!filter) return apiError('invalid_request', { fields: ['filter'] })
  if (selection) {
    const hasFilter = ['date', 'item_id', 'member_id', 'unsorted', 'without_item'].some((k) => q.has(k))
    if (hasFilter) return apiError('invalid_request', { fields: ['selection'] })
    const t = db.albumTickets.get(selection)
    if (!t || t.used || t.bookId !== g.book.id || t.member !== g.book.me || t.expires < Date.now())
      return apiError('not_found')
    if (consume) t.used = true
  }
  if (request.method === 'HEAD') return new HttpResponse(null, { status: 200, headers: zipHeaders })
  return new HttpResponse(EMPTY_ZIP as Uint8Array<ArrayBuffer>, { headers: zipHeaders })
}

const zipHeaders = {
  'Content-Type': 'application/zip',
  'Content-Disposition': 'attachment; filename="album.zip"',
  'Cache-Control': 'private, no-store',
}

const download = [
  http.post(api(`${A}/downloads`), async ({ request, params }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const g = guardBook(String(params.bookId))
    if ('error' in g) return g.error
    const b = await readBody(request)
    const ids = Array.isArray(b.ids) ? b.ids.map(String) : []
    if (ids.length < 1 || ids.length > 10000 || new Set(ids).size !== ids.length)
      return apiError('invalid_request', { fields: ['ids'] })
    if (ids.some((id) => visiblePhoto(g.book.id, id, g.book.me)?.state !== 'ready')) return apiError('not_found')
    const open = [...db.albumTickets.values()].filter(
      (t) => t.member === g.book.me && !t.used && t.expires > Date.now(),
    )
    if (open.length >= 10)
      return HttpResponse.json(
        { error: { code: 'download_limit', message: 'download limit', details: {} } },
        { status: 429, headers: { 'Retry-After': '60' } },
      )
    const selection = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))))
      .replace(/\+/g, '-')
      .replace(/\//g, '_')
      .replace(/=+$/, '')
    const expires = Date.now() + 5 * 60_000
    db.albumTickets.set(selection, { bookId: g.book.id, member: g.book.me, ids, expires, used: false })
    return HttpResponse.json({ selection, expires_at: new Date(expires).toISOString() }, { status: 201 })
  }),
  http.head(api(`${A}/download`), ({ request, params }) => zipAnswer(request, params.bookId, false)),
  http.get(api(`${A}/download`), ({ request, params }) => zipAnswer(request, params.bookId, true)),
]

/** Milestone 8: 共享图册 (api.md). Not mocked: upload activity (always empty) and 设为配图. */
export const albumHandlers = [...upload, ...download, ...organise, ...reads]
