import { HttpResponse, http } from 'msw'
import type { Attachment, Book, Item } from '@/api/types'
import { dateRange } from '@/lib/time'
import {
  ALLOWED_MIME,
  findVisible,
  inboxOf,
  MAX_BYTES,
  MAX_FILES_PER_TARGET,
  MAX_PHOTOS_PER_TARGET,
  pageOf,
  photosOn,
  roleFor,
  targetExists,
  viewAttachment,
  type FilingType,
} from '../attachments'
import { bookMembers, bumped, commit, db, dayRecord, findBook, moveToTrash, type OpRecord } from '../db'
import { contentUrl, PLACEHOLDER } from '../fixtures/sampleAttachments'
import {
  api,
  apiError,
  guardBook,
  guardSession,
  guardVersion,
  guardWrite,
  ifMatch,
  latency,
  readBody,
  written,
} from '../http'
import { newId } from '../ids'
import { idempotent } from '../idempotency'

const FILING: FilingType[] = ['expense', 'booking', 'item']
const PHOTO_TARGETS = ['item', 'day', 'book'] as const
type PhotoTarget = (typeof PHOTO_TARGETS)[number]
const ORIGINS = ['external', 'own', 'ai_generated'] as const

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

const join = (request: Request) => ({ join: request.headers.get('X-Change-Set') })

async function readForm(request: Request): Promise<FormData | null> {
  try {
    return await request.formData()
  } catch {
    return null
  }
}

/**
 * The form's parts as the server reads them (openapi encoding): only the
 * names it knows, each once; `target` and `photo` must be `application/json`
 * parts holding one object, `taken_at` plain text. Anything else is 400.
 */
async function readParts(
  form: FormData,
  allowed: string[],
): Promise<{ json: Record<string, Record<string, unknown>>; takenAt: string | null } | Response> {
  const json: Record<string, Record<string, unknown>> = {}
  let takenAt: string | null = null
  const names = [...form.keys()]
  for (const name of new Set(names)) {
    if (names.filter((n) => n === name).length > 1) return apiError('invalid_request', { fields: ['body'] })
    if (name === 'file') continue
    if (!allowed.includes(name)) return apiError('invalid_request', { fields: ['body'] })
    const v = form.get(name)
    if (name === 'taken_at') {
      const raw = typeof v === 'string' ? v : await (v as Blob).text()
      const ok = !Number.isNaN(Date.parse(raw)) && /^\d{4}-\d{2}-\d{2}T/.test(raw)
      if (!ok) return apiError('invalid_request', { fields: ['taken_at'] })
      takenAt = new Date(raw).toISOString()
      continue
    }
    if (typeof v === 'string' || !v || v.type.split(';')[0] !== 'application/json')
      return apiError('invalid_request', { fields: [name] })
    try {
      const parsed = JSON.parse(await v.text()) as unknown
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('not an object')
      json[name] = parsed as Record<string, unknown>
    } catch {
      return apiError('invalid_request', { fields: [name] })
    }
  }
  return { json, takenAt }
}

/** The uploaded file, checked for type and size; or the refusal (400 `file`, 413). */
async function readFile(form: FormData, imagesOnly: boolean): Promise<{ file: File; bytes: Uint8Array } | Response> {
  const file = form.get('file')
  if (!file || typeof file === 'string' || !file.name) return apiError('invalid_request', { fields: ['file'] })
  const type = file.type || 'application/octet-stream'
  if (file.size === 0 || (type !== 'application/octet-stream' && !ALLOWED_MIME.has(type)))
    return apiError('invalid_request', { fields: ['file'] })
  if (imagesOnly && type === 'application/pdf') return apiError('invalid_request', { fields: ['file'] })
  if (file.size > MAX_BYTES) return apiError('payload_too_large')
  return { file, bytes: new Uint8Array(await file.arrayBuffer()) }
}

/** A target object with exactly `type` and `id`, `type` one of `types`. */
function readTarget<T extends string>(raw: Record<string, unknown> | undefined, types: readonly T[]) {
  if (!raw) return null
  const keys = Object.keys(raw)
  const ok = keys.length === 2 && types.includes(raw.type as T) && typeof raw.id === 'string' && raw.id.length > 0
  return ok ? { type: raw.type as T, id: raw.id as string } : null
}

function newAttachment(book: Book, file: File, size: number, fields: Partial<Attachment>): Attachment {
  const now = new Date().toISOString()
  const id = newId()
  return {
    id,
    book_id: book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: book.me,
    role: 'inbox',
    mime: file.type,
    size,
    filename: file.name || 'file',
    taken_at: null,
    uploaded_by_member_id: book.me,
    visibility: 'private',
    target: null,
    photo: null,
    urls: { content: contentUrl(book.id, id, 'content'), thumb: contentUrl(book.id, id, 'thumb') },
    ...fields,
  }
}

const readHandlers = [
  // Paged like every list (openapi listInbox): 20 by default, 100 at most, 400 for a bad limit or cursor.
  // There is no GET /books/{id}/attachments: the files of an entity are read one by one from its attachment_ids.
  http.get(api('/books/:bookId/inbox'), async ({ params, request }) => {
    await latency()
    const r = readable(params.bookId)
    if ('error' in r) return r.error
    const page = pageOf(inboxOf(r.book), new URL(request.url).searchParams)
    return 'bad' in page ? apiError('invalid_request', { fields: [page.bad] }) : HttpResponse.json(page)
  }),

  http.get(api('/books/:bookId/attachments/:id'), async ({ params }) => {
    await latency()
    const r = readable(params.bookId)
    if ('error' in r) return r.error
    const a = findVisible(r.book, params.id)
    return a ? HttpResponse.json(viewAttachment(a)) : apiError('not_found')
  }),

  ...(['content', 'thumb'] as const).map((kind) =>
    http.get(api(`/books/:bookId/attachments/:id/${kind}`), async ({ params }) => {
      await latency()
      const r = readable(params.bookId)
      if ('error' in r) return r.error
      const a = findVisible(r.book, params.id)
      const stored = a ? db.files.get(a.id) : undefined
      if (!a || !stored) return apiError('not_found')
      // A PDF's thumbnail is a rendered page on the real server; here, a placeholder picture.
      const pdfThumb = kind === 'thumb' && stored.mime === 'application/pdf'
      const bytes = pdfThumb ? PLACEHOLDER.screen : stored.bytes
      return new HttpResponse(bytes.slice().buffer, {
        headers: { 'Content-Type': pdfThumb ? 'image/png' : stored.mime, 'Cache-Control': 'private' },
      })
    }),
  ),
]

const fileHandlers = [
  http.post(api('/books/:bookId/attachments'), ({ params, request }) =>
    idempotent(request, () => uploadAttachment(params.bookId, request)),
  ),

  http.post(api('/books/:bookId/attachments/:id/file'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const a = findVisible(r.book, params.id)
    if (!a) return apiError('not_found')
    const conflict = guardVersion(request, viewAttachment(a), true)
    if (conflict) return conflict
    if (a.role !== 'inbox') return apiError('rule_violation', { rule: 'attachment_already_filed' })
    const body = await readBody(request)
    const target = readTarget(body.target as Record<string, unknown> | undefined, FILING)
    if (!target || Object.keys(body).length !== 1) return apiError('invalid_request', { fields: ['target'] })
    const { type, id } = target
    if (!targetExists(r.book, type, id)) return apiError('invalid_request', { fields: ['target'] })
    if (filesOn(r.book.id, type, id) >= MAX_FILES_PER_TARGET)
      return apiError('rule_violation', { rule: 'attachment_limit' })
    const next = bumped(a, { role: roleFor(type), target: { type, id } }, r.book.me)
    const cs = commit(
      r.book.id,
      [{ collection: 'attachments', id: a.id, action: 'update', before: a, after: next }],
      join(request),
    )
    return written(viewAttachment(next), cs)
  }),

  http.delete(api('/books/:bookId/attachments/:id'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const a = findVisible(r.book, params.id)
    if (!a) return apiError('not_found')
    const conflict = guardVersion(request, viewAttachment(a), true)
    if (conflict) return conflict
    moveToTrash('attachments', a, r.book.me)
    const ops: OpRecord[] = [{ collection: 'attachments', id: a.id, action: 'delete', before: a, after: null }]
    const pointer = pointerOp(r.book, a, null)
    if (pointer) ops.push(pointer)
    const cs = commit(r.book.id, ops, join(request))
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]

// --- 配图 ----------------------------------------------------------------------

/** The item or book whose photo field points at `photo` (or should), as an update to `next`. */
function pointerOp(book: Book, photo: Attachment, next: string | null): OpRecord | null {
  const t = photo.target
  if (photo.role !== 'photo' || !t) return null
  if (t.type === 'item') {
    const item = db.items.find((i) => i.id === t.id && i.book_id === book.id)
    if (!item || (next === null && item.cover_photo_id !== photo.id)) return null
    return {
      collection: 'items',
      id: item.id,
      action: 'update',
      before: item,
      after: bumped(item, { cover_photo_id: next }, book.me),
    }
  }
  if (t.type === 'day') {
    // A day's 配图 is a day operation like its city or title (entity `day`, its date), in the same group.
    // Only a chosen main picture is cleared (openapi: the earliest is the default, nothing to clear).
    const before = dayRecord(book.id, t.id)
    if (next === null && before.photo_id !== photo.id) return null
    return {
      collection: 'days',
      id: before.id,
      action: 'update',
      before,
      after: bumped(before, { photo_id: next }, book.me),
    }
  }
  if (t.type === 'book') {
    const stored = findBook(book.id)
    if (!stored || (next === null && stored.cover_photo_id !== photo.id)) return null
    return {
      collection: 'books',
      id: stored.id,
      action: 'update',
      before: stored,
      after: bumped(stored, { cover_photo_id: next }, book.me),
    }
  }
  return null
}

/** Does the book cover, day or item exist; and, for an item, what kind of place it is. */
function photoTargetOk(book: Book, type: PhotoTarget, id: string): { item?: Item } | null {
  if (type === 'item') {
    const item = db.items.find((i) => i.id === id && i.book_id === book.id)
    return item ? { item } : null
  }
  if (type === 'book') return id === book.id ? {} : null
  return dateRange(book.start_date, book.end_date).includes(id) ? {} : null
}

const CREDIT_KEYS = ['source_name', 'source_url', 'origin', 'author', 'license']
const creditText = (v: unknown) =>
  typeof v === 'string' && v.trim() !== '' && [...v].length <= 200 && !/\p{Cc}/u.test(v)

/**
 * The `photo` part (openapi PhotoSourceInput, 0.7.0). From the web or an AI:
 * source name, https original address, author and licence, all required. A
 * picture of my own (`own`) may leave out (or send null for) the address and
 * the licence; a left-out source name or author becomes my name in the book.
 * `source_name` and `author` are never null.
 */
function readCredit(raw: Record<string, unknown> | undefined, myName: string): NonNullable<Attachment['photo']> | null {
  if (!raw || Object.keys(raw).some((k) => !CREDIT_KEYS.includes(k))) return null
  const origin = raw.origin as (typeof ORIGINS)[number]
  if (!ORIGINS.includes(origin)) return null
  const own = origin === 'own'
  const text = (k: string) => (own && raw[k] === undefined) || creditText(raw[k])
  const optional = (k: string) => (own && (raw[k] === undefined || raw[k] === null)) || creditText(raw[k])
  if (!text('source_name') || !text('author') || !optional('license')) return null
  const url = raw.source_url
  const urlOk = typeof url === 'string' && /^https:\/\/[^\s/@]+(\/\S*)?$/i.test(url)
  if (!urlOk && !(own && (url === undefined || url === null))) return null
  return {
    origin,
    source_name: typeof raw.source_name === 'string' ? raw.source_name : myName,
    source_url: typeof url === 'string' ? url : null,
    author: typeof raw.author === 'string' ? raw.author : myName,
    license: typeof raw.license === 'string' ? raw.license : null,
  }
}

const photoHandlers = [
  // Adds one 配图 (at most 6 per target); never replaces, never needs If-Match.
  http.post(api('/books/:bookId/photos'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    if (ifMatch(request) !== null || request.headers.has('If-Match'))
      return apiError('invalid_request', { fields: ['If-Match'] })
    const form = await readForm(request)
    if (!form) return apiError('invalid_request', { fields: ['Content-Type'] })
    const parts = await readParts(form, ['target', 'photo', 'taken_at'])
    if (parts instanceof Response) return parts
    const target = readTarget(parts.json.target, PHOTO_TARGETS)
    if (!target) return apiError('invalid_request', { fields: ['target'] })
    const myName = bookMembers(r.book.id).find((m) => m.id === r.book.me)?.name ?? ''
    const credit = readCredit(parts.json.photo, myName)
    if (!credit) return apiError('invalid_request', { fields: ['photo'] })
    const found = photoTargetOk(r.book, target.type, target.id)
    if (!found) return apiError('invalid_request', { fields: ['target'] })
    // product design §8.6: an AI picture is not passed off as the real place.
    if (credit.origin === 'ai_generated' && (found.item?.type === 'stay' || found.item?.type === 'sight'))
      return apiError('rule_violation', { rule: 'photo_origin_restricted' })
    if (photosOn(r.book.id, target.type, target.id).length >= MAX_PHOTOS_PER_TARGET)
      return apiError('rule_violation', { rule: 'photo_limit' })
    const read = await readFile(form, true)
    if (read instanceof Response) return read
    const a = newAttachment(r.book, read.file, read.bytes.length, {
      role: 'photo',
      visibility: 'book',
      target,
      photo: credit,
      taken_at: parts.takenAt,
    })
    db.files.set(a.id, { bytes: read.bytes, mime: read.file.type })
    const cs = commit(
      r.book.id,
      [{ collection: 'attachments', id: a.id, action: 'create', before: null, after: a }],
      join(request),
    )
    return written(viewAttachment(a), cs, 201)
  }),
]

/** POST /books/{id}/attachments (behind `idempotent`, like the backend). */
async function uploadAttachment(bookId: unknown, request: Request): Promise<Response> {
  const r = writable(request, bookId)
  if ('error' in r) return r.error
  const form = await readForm(request)
  if (!form) return apiError('invalid_request', { fields: ['Content-Type'] })
  const parts = await readParts(form, ['target', 'taken_at'])
  if (parts instanceof Response) return parts
  const target = 'target' in parts.json ? readTarget(parts.json.target, FILING) : null
  if ('target' in parts.json && !target) return apiError('invalid_request', { fields: ['target'] })
  if (target && !targetExists(r.book, target.type, target.id))
    return apiError('invalid_request', { fields: ['target'] })
  const read = await readFile(form, false)
  if (read instanceof Response) return read
  if (target && filesOn(r.book.id, target.type, target.id) >= MAX_FILES_PER_TARGET)
    return apiError('rule_violation', { rule: 'attachment_limit' })
  const a = newAttachment(r.book, read.file, read.bytes.length, {
    role: target ? roleFor(target.type) : 'inbox',
    target,
    taken_at: parts.takenAt,
  })
  db.files.set(a.id, { bytes: read.bytes, mime: read.file.type })
  const cs = commit(
    r.book.id,
    [{ collection: 'attachments', id: a.id, action: 'create', before: null, after: a }],
    join(request),
  )
  return written(viewAttachment(a), cs, 201)
}

export const attachmentHandlers = [...readHandlers, ...fileHandlers, ...photoHandlers]

/** Vouchers or receipts on one expense, booking or item (not 配图). */
function filesOn(bookId: string, type: FilingType, id: string): number {
  return db.attachments.filter(
    (a) => a.book_id === bookId && a.role !== 'photo' && a.target?.type === type && a.target.id === id,
  ).length
}
