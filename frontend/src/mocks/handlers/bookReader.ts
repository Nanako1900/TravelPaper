import { HttpResponse, http } from 'msw'
import type { DayJournal, ShareInclude, ShareSettings } from '@/api/book.types'
import type { Book, Journal } from '@/api/types'
import { bookMembers, bumped, commit, db, type OpRecord } from '../db'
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
import { buildPublicBook, publicPhotoIds, shareByToken } from '../publicBook'
import { scenario } from '../scenario'
import { pageHandlers } from './bookPages'

const DATE = /^\d{4}-\d{2}-\d{2}$/
/** data-model.md Journal: up to 5000 characters. */
export const JOURNAL_LIMIT = 5000
const INCLUDE_KEYS: (keyof ShareInclude)[] = ['stay_names', 'external_photos', 'journals', 'ledger', 'tax_refunds']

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
    const text = typeof raw === 'string' && raw.trim() ? raw : raw === null || raw === '' ? null : undefined
    if (text === undefined || (text !== null && [...text].length > JOURNAL_LIMIT)) {
      return apiError('invalid_request', { fields: ['body_md'] })
    }
    const mine = db.journals.find((j) => j.book_id === r.book.id && j.date === date && j.member_id === r.book.me)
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
  let s = db.shares.get(bookId)
  if (!s) {
    s = {
      enabled: false,
      token: null,
      expires_on: null,
      mode: 'live',
      include: { stay_names: false, external_photos: false, journals: false, ledger: false, tax_refunds: false },
      version: 0,
      updated_at: null,
      updated_by_member_id: null,
    }
    db.shares.set(bookId, s)
  }
  return s
}

function viewShare(s: StoredShare, origin: string): ShareSettings {
  return { ...s, include: { ...s.include }, url: s.enabled && s.token ? `${origin}/s/${s.token}` : null }
}

/** The settings after a PUT body, or the names of the bad fields. */
function applySharePatch(book: Book, s: StoredShare, body: Record<string, unknown>): StoredShare | string[] {
  const bad: string[] = []
  const next: StoredShare = { ...s, include: { ...s.include } }
  if ('enabled' in body) {
    if (typeof body.enabled !== 'boolean') bad.push('enabled')
    else if (body.enabled !== s.enabled) {
      next.enabled = body.enabled
      // Off: the link stops working. On again: a new link, never the old one.
      next.token = body.enabled ? newToken() : null
    }
  }
  if (body.rotate === true && next.enabled) next.token = newToken()
  if ('mode' in body) {
    if (body.mode !== 'live' && body.mode !== 'final') bad.push('mode')
    else next.mode = body.mode
  }
  if ('expires_on' in body) {
    const d = body.expires_on
    if (d === null) next.expires_on = null
    else if (typeof d === 'string' && DATE.test(d)) next.expires_on = d
    else bad.push('expires_on')
  }
  if ('include' in body) {
    const inc = body.include
    if (!inc || typeof inc !== 'object') bad.push('include')
    else
      for (const [k, v] of Object.entries(inc)) {
        if (!INCLUDE_KEYS.includes(k as keyof ShareInclude) || typeof v !== 'boolean') bad.push(`include.${k}`)
        else next.include[k as keyof ShareInclude] = v
      }
  }
  if (bad.length) return bad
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
    const next = applySharePatch(r.book, current, await readBody(request))
    if (Array.isArray(next)) return apiError('invalid_request', { fields: next })
    const hasFinal = db.snapshots.some((s) => s.book_id === r.book.id && s.is_current_final)
    if (next.mode === 'final' && !hasFinal) return apiError('rule_violation', { rule: 'no_final' })
    db.shares.set(r.book.id, next)
    return HttpResponse.json(viewShare(next, origin))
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
