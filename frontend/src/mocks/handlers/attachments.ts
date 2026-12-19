import { HttpResponse, http } from 'msw'
import type { Attachment, Book, Item } from '@/api/types'
import { dateRange } from '@/lib/time'
import {
  ALLOWED_MIME,
  findVisible,
  inboxOf,
  MAX_BYTES,
  roleFor,
  targetExists,
  viewAttachment,
  canSeeAttachment,
  type FilingType,
} from '../attachments'
import { bumped, commit, db, dayRecord, daySummary, findBook, moveToTrash, viewBook, type OpRecord } from '../db'
import { contentUrl, PLACEHOLDER } from '../fixtures/sampleAttachments'
import { api, apiError, guardBook, guardSession, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'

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

const text = (form: FormData, name: string): string | null => {
  const v = form.get(name)
  return typeof v === 'string' && v.trim() ? v.trim() : null
}

/** The uploaded file, checked for type and size; or the refusal. */
async function readFile(form: FormData, imagesOnly: boolean): Promise<{ file: File; bytes: Uint8Array } | Response> {
  const file = form.get('file')
  if (!file || typeof file === 'string') return apiError('invalid_request', { fields: ['file'] })
  if (!ALLOWED_MIME.has(file.type) || (imagesOnly && !file.type.startsWith('image/')))
    return apiError('rule_violation', { rule: 'unsupported_file_type' })
  if (file.size > MAX_BYTES) return apiError('payload_too_large')
  return { file, bytes: new Uint8Array(await file.arrayBuffer()) }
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

const validTime = (v: string | null) => (v && !Number.isNaN(Date.parse(v)) ? new Date(v).toISOString() : null)

const readHandlers = [
  http.get(api('/books/:bookId/inbox'), async ({ params }) => {
    await latency()
    const r = readable(params.bookId)
    if ('error' in r) return r.error
    return HttpResponse.json({ items: inboxOf(r.book), next_cursor: null })
  }),

  http.get(api('/books/:bookId/attachments'), async ({ params, request }) => {
    await latency()
    const r = readable(params.bookId)
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const type = q.get('target_type')
    const id = q.get('target_id')
    if (!type || !id) return apiError('invalid_request', { fields: ['target_type', 'target_id'] })
    const items = db.attachments
      .filter((a) => a.book_id === r.book.id && a.target?.type === type && a.target.id === id)
      .filter((a) => canSeeAttachment(a, r.book.me))
      .sort((a, b) => a.created_at.localeCompare(b.created_at))
      .map(viewAttachment)
    return HttpResponse.json({ items, next_cursor: null })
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
  http.post(api('/books/:bookId/attachments'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const form = await readForm(request)
    if (!form) return apiError('invalid_request', { fields: ['file'] })
    const type = text(form, 'target_type') as FilingType | null
    const targetId = text(form, 'target_id')
    if (type && (!FILING.includes(type) || !targetId))
      return apiError('invalid_request', { fields: ['target_type', 'target_id'] })
    if (type && targetId && !targetExists(r.book, type, targetId)) return apiError('not_found')
    const read = await readFile(form, false)
    if (read instanceof Response) return read
    const a = newAttachment(r.book, read.file, read.bytes.length, {
      role: type ? roleFor(type) : 'inbox',
      target: type && targetId ? { type, id: targetId } : null,
      taken_at: validTime(text(form, 'taken_at')),
    })
    db.files.set(a.id, { bytes: read.bytes, mime: read.file.type })
    const cs = commit(
      r.book.id,
      [{ collection: 'attachments', id: a.id, action: 'create', before: null, after: a }],
      join(request),
    )
    return written(viewAttachment(a), cs, 201)
  }),

  http.post(api('/books/:bookId/attachments/:id/file'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const a = findVisible(r.book, params.id)
    if (!a) return apiError('not_found')
    const conflict = guardVersion(request, viewAttachment(a), true)
    if (conflict) return conflict
    if (a.role === 'photo') return apiError('rule_violation', { rule: 'not_filable' })
    const body = await readBody(request)
    const target = body.target as { type?: unknown; id?: unknown } | undefined
    const type = target?.type as FilingType
    const id = typeof target?.id === 'string' ? target.id : ''
    if (!FILING.includes(type) || !id) return apiError('invalid_request', { fields: ['target'] })
    if (!targetExists(r.book, type, id)) return apiError('not_found')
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
    const before = { ...dayRecord(book.id, t.id), photo_id: daySummary(book.id, t.id).photo_id }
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

interface PhotoTargetState {
  /** The day, item or book as the API returns it: `details.current` on a conflict. */
  entity: { version: number }
  current: string | null
  item?: Item
}

function photoTarget(book: Book, type: PhotoTarget, id: string): PhotoTargetState | null {
  if (type === 'item') {
    const item = db.items.find((i) => i.id === id && i.book_id === book.id)
    return item ? { entity: item, current: item.cover_photo_id, item } : null
  }
  if (type === 'book') {
    const stored = findBook(book.id)
    return stored && id === book.id ? { entity: viewBook(stored), current: stored.cover_photo_id } : null
  }
  if (!dateRange(book.start_date, book.end_date).includes(id)) return null
  const day = daySummary(book.id, id)
  return { entity: day, current: day.photo_id }
}

function readCredit(form: FormData): Attachment['photo'] | Response {
  const origin = text(form, 'origin') as (typeof ORIGINS)[number] | null
  const sourceName = text(form, 'source_name')
  const sourceUrl = text(form, 'source_url')
  const fields: string[] = []
  if (!origin || !ORIGINS.includes(origin)) fields.push('origin')
  if (!sourceName || sourceName.length > 80) fields.push('source_name')
  if ((origin === 'external' && !sourceUrl) || (sourceUrl && !/^https?:\/\/\S+$/i.test(sourceUrl)))
    fields.push('source_url')
  const author = text(form, 'author')
  const license = text(form, 'license')
  if ((author?.length ?? 0) > 80) fields.push('author')
  if ((license?.length ?? 0) > 80) fields.push('license')
  if (fields.length > 0 || !origin || !sourceName) return apiError('invalid_request', { fields })
  return { origin, source_name: sourceName, source_url: sourceUrl, author, license }
}

const photoHandlers = [
  http.post(api('/books/:bookId/photos'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const form = await readForm(request)
    if (!form) return apiError('invalid_request', { fields: ['file'] })
    const type = text(form, 'target_type') as PhotoTarget | null
    const id = text(form, 'target_id')
    if (!type || !PHOTO_TARGETS.includes(type) || !id)
      return apiError('invalid_request', { fields: ['target_type', 'target_id'] })
    const credit = readCredit(form)
    if (credit instanceof Response) return credit
    const target = photoTarget(r.book, type, id)
    if (!target) return apiError('not_found')
    const conflict = guardVersion(request, target.entity, true)
    if (conflict) return conflict
    // product design §8.6: an AI picture is not passed off as the real place.
    if (credit?.origin === 'ai_generated' && (target.item?.type === 'stay' || target.item?.type === 'sight'))
      return apiError('rule_violation', { rule: 'ai_photo_on_place' })
    const read = await readFile(form, true)
    if (read instanceof Response) return read
    const a = newAttachment(r.book, read.file, read.bytes.length, {
      role: 'photo',
      visibility: 'book',
      target: { type, id },
      photo: credit,
    })
    db.files.set(a.id, { bytes: read.bytes, mime: read.file.type })
    const ops: OpRecord[] = [{ collection: 'attachments', id: a.id, action: 'create', before: null, after: a }]
    const old = target.current ? db.attachments.find((x) => x.id === target.current) : undefined
    if (old) {
      moveToTrash('attachments', old, r.book.me)
      ops.push({ collection: 'attachments', id: old.id, action: 'delete', before: old, after: null })
    }
    const pointer = pointerOp(r.book, a, a.id)
    if (pointer) ops.push(pointer)
    const cs = commit(r.book.id, ops, join(request))
    return written(viewAttachment(a), cs, 201)
  }),
]

export const attachmentHandlers = [...readHandlers, ...fileHandlers, ...photoHandlers]
