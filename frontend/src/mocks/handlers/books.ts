import { HttpResponse, http } from 'msw'
import type { Book, Member } from '@/api/types'
import { bookMembers, bumped, commit, db, listEntry, overview, viewBook } from '../db'
import { TIMEZONE } from '../fixtures/sampleTrip'
import {
  api,
  apiError,
  guardBook,
  guardSession,
  guardVersion,
  guardWrite,
  latency,
  paginate,
  readBody,
  written,
} from '../http'
import { newId } from '../ids'
import { scenario } from '../scenario'
import { nameProblem, pointCount, trimName } from '@/lib/names'

const DATE = /^\d{4}-\d{2}-\d{2}$/

export const bookHandlers = [
  http.get(api('/books'), async ({ request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    if (scenario() === 'error') return apiError('internal')
    // Deleted books stay listed for 7 days (restorable); books I left are gone.
    const since = new Date(Date.now() - 7 * 86_400_000).toISOString()
    const mine = (b: Book) => (db.members.find((m) => m.id === b.me)?.status ?? 'active') === 'active'
    // The last claimed member who left (and so deleted it) still sees it, to restore it (0.7.0).
    const restorable = (b: Book) => db.lastDeparture.get(b.id) === b.me && Boolean(b.deleted_at)
    const listed = db.books.filter((b) => (mine(b) || restorable(b)) && (!b.deleted_at || b.deleted_at >= since))
    const items = scenario() === 'empty' ? [] : listed.map(listEntry)
    return paginate(request, items, (b) => b.id)
  }),

  http.post(api('/books'), async ({ request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const body = await readBody(request)
    const title = typeof body.title === 'string' ? body.title.trim() : ''
    const start = String(body.start_date ?? '')
    const end = String(body.end_date ?? '')
    if (!title || pointCount(title) > 80 || !DATE.test(start) || !DATE.test(end) || end < start) {
      return apiError('invalid_request', { fields: ['title', 'start_date', 'end_date'] })
    }
    const names = memberNames(body.member_names)
    if (!names) return apiError('invalid_request', { fields: ['member_names'] })
    const now = new Date().toISOString()
    const id = newId()
    const meId = newId()
    const book: Book = {
      id,
      book_id: id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: meId,
      title,
      start_date: start,
      end_date: end,
      timezone: typeof body.timezone === 'string' ? body.timezone : TIMEZONE,
      local_currency: typeof body.local_currency === 'string' ? body.local_currency : 'JPY',
      settle_currency: typeof body.settle_currency === 'string' ? body.settle_currency : 'JPY',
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
      updated_by_member_id: meId,
      name: db.user.display_name,
      claimed: true,
      status: 'active',
      color: 0,
      avatar_url: null,
      order: 1,
    }
    const others = names.map((name, i) => unclaimedMember(id, name, i + 2, now, meId))
    const cs = commit(
      id,
      [
        { collection: 'books', id, action: 'create', before: null, after: book },
        { collection: 'members', id: meId, action: 'create', before: null, after: me },
        ...others.map((m) => ({
          collection: 'members' as const,
          id: m.id,
          action: 'create' as const,
          before: null,
          after: m,
        })),
      ],
      { actor: { member_id: meId, via: 'web', ai_connection_id: null, client_name: null } },
    )
    db.invite.set(id, { enabled: true, token: `invite-${id}` })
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
      r.book.me,
    )
    const cs = commit(
      r.book.id,
      [{ collection: 'books', id: r.book.id, action: 'update', before: r.book, after: next }],
      {
        join: request.headers.get('X-Change-Set'),
      },
    )
    return written(viewBook(next), cs)
  }),

  ...(['archive', 'unarchive'] as const).map((action) =>
    http.post(api(`/books/:bookId/${action}`), ({ params, request }) => {
      const blocked = guardWrite(request)
      if (blocked) return blocked
      const r = guardBook(String(params.bookId))
      if ('error' in r) return r.error
      const next = bumped(r.book, { archived: action === 'archive' }, r.book.me)
      const cs = commit(r.book.id, [
        { collection: 'books', id: r.book.id, action: 'update', before: r.book, after: next },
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
    // openapi NameInput: trimmed 1–20 code points, no controls, U+200B or bidi controls (lib/names).
    if (typeof body.name !== 'string' || nameProblem(body.name))
      return apiError('invalid_request', { fields: ['name'] })
    const name = trimName(body.name)
    const now = new Date().toISOString()
    const order = bookMembers(r.book.id).length + 1
    const m: Member = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: r.book.me,
      name,
      claimed: false,
      status: 'active',
      color: order - 1,
      avatar_url: null,
      order,
    }
    const cs = commit(r.book.id, [{ collection: 'members', id: m.id, action: 'create', before: null, after: m }])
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
]

function pick(body: Record<string, unknown>, keys: string[]): Partial<Book> {
  return Object.fromEntries(Object.entries(body).filter(([k]) => keys.includes(k))) as Partial<Book>
}

/** `member_names`: optional, each 1–20 characters, no duplicates. null = invalid. */
function memberNames(raw: unknown): string[] | null {
  if (raw === undefined) return []
  if (!Array.isArray(raw)) return null
  if (raw.some((n) => typeof n !== 'string' || nameProblem(n))) return null
  const names = raw.map((n) => trimName(String(n)))
  if (new Set(names).size !== names.length) return null
  return names
}

function unclaimedMember(bookId: string, name: string, order: number, now: string, by: string): Member {
  return {
    id: newId(),
    book_id: bookId,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: by,
    name,
    claimed: false,
    status: 'active',
    color: order - 1,
    avatar_url: null,
    order,
  }
}
