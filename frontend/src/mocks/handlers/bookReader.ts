import { HttpResponse, http } from 'msw'
import type { DayJournal, ShareIncludeKey, ShareSettings } from '@/api/book.types'
import type { Book, Journal } from '@/api/types'
import { bookMembers, bumped, commit, db, type OpRecord } from '../db'
import { timestampDate } from '@/lib/time'
import { bookArchive, bookMarkdown } from '../exportBook'
import type { StoredShare } from '../fixtures/sampleBook'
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
import { buildPublicBook, publicPhotoIds, shareByToken, shareExpired } from '../publicBook'
import { scenario } from '../scenario'
import { pageHandlers } from './bookPages'

const DATE = /^\d{4}-\d{2}-\d{2}$/
/** openapi Journal body: up to 65536 characters (the web form keeps its own, shorter limit). */
export const JOURNAL_LIMIT = 65536
const INCLUDE_KEYS: ShareIncludeKey[] = ['stay_names', 'external_photos', 'ledger', 'tax_refunds']
const SHARE_KEYS = ['enabled', 'mode', 'rotate', 'include', 'expires_at', 'expires_on']

function inTrip(book: Book, date: string): boolean {
  return DATE.test(date) && date >= book.start_date && date <= book.end_date
}

function dayJournal(book: Book, date: string): DayJournal {
  const order = new Map(bookMembers(book.id).map((m) => [m.id, m.order]))
  const entries = db.journals
    .filter((j) => j.book_id === book.id && j.date === date)
    .sort((a, b) => (order.get(a.member_id) ?? 0) - (order.get(b.member_id) ?? 0))
  return { date, entries }
}

/** My entry written, changed or removed: one operation, undoable like any other. */
function journalOp(book: Book, date: string, mine: Journal | undefined, text: string | null): OpRecord | null {
  if (text === null) {
    return mine ? { collection: 'journals', id: mine.id, action: 'delete', before: mine, after: null } : null
  }
  if (mine) {
    return {
      collection: 'journals',
      id: mine.id,
      action: 'update',
      before: mine,
      after: bumped(mine, { body_md: text }, book.me),
    }
  }
  const now = new Date().toISOString()
  const created: Journal = {
    id: newId(),
    book_id: book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: book.me,
    member_id: book.me,
    date,
    body_md: text,
  }
  return { collection: 'journals', id: created.id, action: 'create', before: null, after: created }
}

const journalHandlers = [
  http.get(api('/books/:bookId/journal/:date'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const date = String(params.date)
    if (!inTrip(r.book, date)) return apiError('not_found')
    return HttpResponse.json(dayJournal(r.book, date))
  }),

  // Writes only the caller's own entry: there is no way to name someone else.
  http.put(api('/books/:bookId/journal/:date'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const date = String(params.date)
    if (!inTrip(r.book, date)) return apiError('not_found')
    const body = await readBody(request)
    const raw = body.body_md
    // null and "" remove; any other text (even blank) is kept as written.
    const text = typeof raw === 'string' && raw !== '' ? raw : raw === null || raw === '' ? null : undefined
    if (text === undefined || Object.keys(body).length !== 1 || (text !== null && [...text].length > JOURNAL_LIMIT)) {
      return apiError('invalid_request', { fields: ['body_md'] })
    }
    const mine = db.journals.find((j) => j.book_id === r.book.id && j.date === date && j.member_id === r.book.me)
    // No entry yet: If-Match may be left out or "0"; any other version names an entry that is not there.
    const sent = ifMatch(request)
    if (!mine && sent !== null && sent !== 0) return apiError('not_found')
    if (mine) {
      // Written meanwhile (another tab, or my AI) while this page thought there was nothing yet.
      if (ifMatch(request) === null) return apiError('version_conflict', { current: mine })
      const conflict = guardVersion(request, mine, true)
      if (conflict) return conflict
    }
    const op = journalOp(r.book, date, mine, text)
    if (!op) return HttpResponse.json(dayJournal(r.book, date))
    const cs = commit(r.book.id, [op], { join: request.headers.get('X-Change-Set') })
    return written(dayJournal(r.book, date), cs)
  }),
]

const newToken = () => `share-${newId().slice(-8)}${Math.random().toString(36).slice(2, 10)}`

function shareOf(bookId: string): StoredShare {
  const found = db.shares.get(bookId)
  if (found) return found
  const fresh: StoredShare = {
    enabled: false,
    token: null,
    expires_on: null,
    expires_at: null,
    mode: 'live',
    include: { stay_names: false, external_photos: false, journals: false, ledger: false, tax_refunds: false },
    version: 0,
    updated_at: null,
    updated_by_member_id: null,
  }
  db.shares.set(bookId, fresh)
  return fresh
}

/** Like the backend: an expired link still shows as on, with its address, until it is renewed or turned off. */
function viewShare(s: StoredShare, origin: string): ShareSettings {
  const on = s.enabled && s.token
  return { ...s, include: { ...s.include }, token: on ? s.token : null, url: on ? `${origin}/s/${s.token}` : null }
}

/** The first instant after `date` in `timeZone` (the backend's endOfDay): the link stops then. */
export function endOfDayIn(date: string, timeZone: string): string {
  let lo = Date.parse(`${date}T00:00:00Z`) - 86_400_000
  let hi = lo + 3 * 86_400_000
  while (hi - lo > 1000) {
    const mid = lo + Math.floor((hi - lo) / 2000) * 1000
    if (timestampDate(new Date(mid).toISOString(), timeZone) > date) hi = mid
    else lo = mid
  }
  return new Date(hi).toISOString().replace('.000Z', 'Z')
}

const isBool = (v: unknown): v is boolean => typeof v === 'boolean'

/**
 * The settings after a PUT body (openapi SharePatch, backend sharing.update),
 * or the names of the bad fields: only known keys; `include` merges key by
 * key and `journals` may only be false; at most one of `expires_at` /
 * `expires_on`; `rotate` only when the result is on.
 */
function applySharePatch(book: Book, s: StoredShare, body: Record<string, unknown>): StoredShare | string[] {
  if (Object.keys(body).some((k) => !SHARE_KEYS.includes(k))) return ['body']
  const next: StoredShare = { ...s, include: { ...s.include } }
  if ('enabled' in body && !isBool(body.enabled)) return ['enabled']
  if ('rotate' in body && !isBool(body.rotate)) return ['rotate']
  if (isBool(body.enabled)) next.enabled = body.enabled
  if (body.rotate === true && !next.enabled) return ['rotate']
  if ('mode' in body) {
    if (body.mode !== 'live' && body.mode !== 'final') return ['mode']
    next.mode = body.mode
  }
  if ('include' in body) {
    const inc = body.include
    if (!inc || typeof inc !== 'object' || Array.isArray(inc)) return ['include']
    for (const [k, v] of Object.entries(inc)) {
      if (k === 'journals' && v === false) continue
      if (!INCLUDE_KEYS.includes(k as ShareIncludeKey) || !isBool(v)) return ['include']
      next.include[k as ShareIncludeKey] = v
    }
  }
  if ('expires_at' in body && 'expires_on' in body) return ['expires_at', 'expires_on']
  if ('expires_on' in body) {
    const d = body.expires_on
    if (d !== null && (typeof d !== 'string' || !DATE.test(d))) return ['expires_on']
    next.expires_on = d
    next.expires_at = d === null ? null : endOfDayIn(d, book.timezone)
  }
  if ('expires_at' in body) {
    const t = body.expires_at
    if (t !== null && (typeof t !== 'string' || Number.isNaN(Date.parse(t)))) return ['expires_at']
    next.expires_at = t === null ? null : new Date(t).toISOString()
    next.expires_on = t === null ? null : timestampDate(new Date(Date.parse(t) - 1).toISOString(), book.timezone)
  }
  // A new link when it is turned on, turned on again after it ran out, or rotated; none while off.
  if (!next.enabled) next.token = null
  else if (!s.enabled || !s.token || body.rotate === true || shareExpired(s)) next.token = newToken()
  return { ...next, version: s.version + 1, updated_at: new Date().toISOString(), updated_by_member_id: book.me }
}

const shareHandlers = [
  http.get(api('/books/:bookId/share'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    return HttpResponse.json(viewShare(shareOf(r.book.id), new URL(request.url).origin))
  }),

  // ASSUMPTION: allowed on an archived book — taking a link back must always work.
  http.put(api('/books/:bookId/share'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const origin = new URL(request.url).origin
    const current = shareOf(r.book.id)
    const conflict = guardVersion(request, viewShare(current, origin), true)
    if (conflict) return conflict
    const body = await readBody(request)
    const next = applySharePatch(r.book, current, body)
    if (Array.isArray(next)) return apiError('invalid_request', { fields: next })
    // A final-mode link needs a 定稿 when it is on, or when final is being chosen now.
    const hasFinal = db.snapshots.some((s) => s.book_id === r.book.id && s.is_current_final)
    if (next.mode === 'final' && (next.enabled || body.mode === 'final') && !hasFinal)
      return apiError('rule_violation', { rule: 'no_final' })
    db.shares.set(r.book.id, next)
    // The change feed records only whether the link is on (openapi setShare).
    return HttpResponse.json(viewShare(next, origin), { headers: { 'Cache-Control': 'no-store' } })
  }),
]

const publicHandlers = [
  // No session, no CSRF: anyone holding a working token. Off, rotated, expired
  // and never-existed all answer the same 404.
  http.get(api('/public/books/:token'), async ({ params }) => {
    await latency()
    if (scenario() === 'error') return apiError('internal')
    const found = shareByToken(String(params.token))
    if (!found) return apiError('not_found')
    return HttpResponse.json(buildPublicBook(found.book, found.share), {
      headers: { 'X-Robots-Tag': 'noindex', 'Cache-Control': 'no-store' },
    })
  }),

  // A picture of the read-only link: only one the payload shows today; anything else is 404.
  http.get(api('/public/books/:token/photos/:photoId'), async ({ params }) => {
    await latency()
    const found = shareByToken(String(params.token))
    if (!found) return apiError('not_found')
    const id = String(params.photoId)
    const stored = db.files.get(id)
    if (!stored || !publicPhotoIds(buildPublicBook(found.book, found.share)).has(id)) return apiError('not_found')
    return new HttpResponse(stored.bytes.slice().buffer, {
      headers: { 'Content-Type': stored.mime, 'Cache-Control': 'no-store', 'X-Robots-Tag': 'noindex' },
    })
  }),
]

const exportHandlers = [
  http.get(api('/books/:bookId/export'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const format = new URL(request.url).searchParams.get('format')
    const name = encodeURIComponent(r.book.title)
    if (format === 'markdown') {
      return new HttpResponse(bookMarkdown(r.book), {
        headers: {
          'Content-Type': 'text/markdown; charset=utf-8',
          'Content-Disposition': `attachment; filename="travelpaper.md"; filename*=UTF-8''${name}.md`,
        },
      })
    }
    if (format === 'archive') {
      const bytes = bookArchive(r.book)
      return new HttpResponse(bytes, {
        headers: {
          'Content-Type': 'application/zip',
          'Content-Disposition': `attachment; filename="travelpaper.zip"; filename*=UTF-8''${name}.zip`,
        },
      })
    }
    return apiError('invalid_request', { fields: ['format'] })
  }),
]

export const bookReaderHandlers = [
  ...pageHandlers,
  ...journalHandlers,
  ...shareHandlers,
  ...publicHandlers,
  ...exportHandlers,
]
