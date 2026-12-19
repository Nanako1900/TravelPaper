import { HttpResponse, http } from 'msw'
import type { Book, Member } from '@/api/types'
import { bookMembers, bumped, commit, db, listEntry, overview, viewBook } from '../db'
import { SAMPLE, TIMEZONE } from '../fixtures/sampleTrip'
import { api, apiError, guardBook, guardSession, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'
import { scenario } from '../scenario'

const DATE = /^\d{4}-\d{2}-\d{2}$/

export const bookHandlers = [
  http.get(api('/books'), async () => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    if (scenario() === 'error') return apiError('internal')
    const items = scenario() === 'empty' ? [] : db.books.map(listEntry)
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.post(api('/books'), async ({ request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const body = await readBody(request)
    const title = typeof body.title === 'string' ? body.title.trim() : ''
    const start = String(body.start_date ?? '')
    const end = String(body.end_date ?? '')
    if (!title || title.length > 80 || !DATE.test(start) || !DATE.test(end) || end < start) {
      return apiError('invalid_request', { fields: ['title', 'start_date', 'end_date'] })
    }
    const now = new Date().toISOString()
    const id = newId()
    const meId = newId()
    const book: Book = {
      id,
      book_id: id,
      version: 1,
      created_at: now,
      updated_at: now,
      title,
      start_date: start,
      end_date: end,
      timezone: typeof body.timezone === 'string' ? body.timezone : TIMEZONE,
      local_currency: typeof body.local_currency === 'string' ? body.local_currency : 'JPY',
      settle_currency: typeof body.settle_currency === 'string' ? body.settle_currency : 'CNY',
      cover_photo_id: null,
      archived: false,
      phase: 'before',
      baseline: null,
      me: meId,
    }
    const me: Member = {
      id: meId,
      book_id: id,
      version: 1,
      created_at: now,
      updated_at: now,
      name: db.user.display_name,
      claimed: true,
      status: 'active',
      color: 0,
      avatar_url: null,
      order: 1,
    }
    const cs = commit(id, 'create book', [
      { collection: 'books', id, action: 'create', title, before: null, after: book },
      { collection: 'members', id: meId, action: 'create', title: me.name, before: null, after: me },
    ])
    return written(viewBook(book), cs, 201)
  }),

  http.get(api('/books/:bookId'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    return 'error' in r ? r.error : HttpResponse.json(overview(r.book))
  }),

  http.patch(api('/books/:bookId'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const conflict = guardVersion(request, r.book, true)
    if (conflict) return conflict
    const body = await readBody(request)
    const next = bumped(
      r.book,
      pick(body, ['title', 'start_date', 'end_date', 'local_currency', 'settle_currency', 'cover_photo_id']),
    )
    const cs = commit(
      r.book.id,
      'update book',
      [{ collection: 'books', id: r.book.id, action: 'update', title: next.title, before: r.book, after: next }],
      request.headers.get('X-Change-Set'),
    )
    return written(viewBook(next), cs)
  }),

  ...(['archive', 'unarchive'] as const).map((action) =>
    http.post(api(`/books/:bookId/${action}`), ({ params, request }) => {
      const blocked = guardWrite(request)
      if (blocked) return blocked
      const r = guardBook(String(params.bookId))
      if ('error' in r) return r.error
      const next = bumped(r.book, { archived: action === 'archive' })
      const cs = commit(r.book.id, action, [
        { collection: 'books', id: r.book.id, action: 'update', title: next.title, before: r.book, after: next },
      ])
      return written(viewBook(next), cs)
    }),
  ),

  http.get(api('/books/:bookId/members'), ({ params }) => {
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    return 'error' in r ? r.error : HttpResponse.json({ items: bookMembers(r.book.id), next_cursor: null })
  }),

  http.post(api('/books/:bookId/members'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const name = typeof body.name === 'string' ? body.name.trim() : ''
    if (!name || name.length > 20) return apiError('invalid_request', { fields: ['name'] })
    const now = new Date().toISOString()
    const order = bookMembers(r.book.id).length + 1
    const m: Member = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      name,
      claimed: false,
      status: 'active',
      color: order - 1,
      avatar_url: null,
      order,
    }
    const cs = commit(r.book.id, 'add member', [
      { collection: 'members', id: m.id, action: 'create', title: name, before: null, after: m },
    ])
    return written(m, cs, 201)
  }),

  http.get(api('/books/:bookId/invite'), ({ params }) => {
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const inv = db.invite.get(r.book.id)
    const url = inv?.enabled ? `${globalThis.location?.origin ?? ''}/join/${inv.token}` : null
    return HttpResponse.json({ enabled: inv?.enabled ?? false, url })
  }),

  http.get(api('/invites/:token'), ({ params }) => {
    const entry = [...db.invite.entries()].find(([, v]) => v.token === params.token && v.enabled)
    const book = entry && db.books.find((b) => b.id === entry[0])
    if (!book) return apiError('not_found')
    const unclaimed = bookMembers(book.id)
      .filter((m) => !m.claimed && m.status === 'active')
      .map(({ id, name, color }) => ({ id, name, color }))
    const inviter = bookMembers(book.id).find((m) => m.id === SAMPLE.members.he)
    return HttpResponse.json({
      title: book.title,
      start_date: book.start_date,
      end_date: book.end_date,
      invited_by: inviter?.name ?? '',
      unclaimed,
    })
  }),
]

function pick(body: Record<string, unknown>, keys: string[]): Partial<Book> {
  return Object.fromEntries(Object.entries(body).filter(([k]) => keys.includes(k))) as Partial<Book>
}
