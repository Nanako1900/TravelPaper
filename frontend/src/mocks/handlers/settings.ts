import { HttpResponse, http } from 'msw'
import type { Book, Member } from '@/api/types'
import { bookMembers, bumped, commit, db, findBook, viewBook, type OpRecord } from '../db'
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
import { nameProblem, trimName } from '@/lib/names'

/**
 * 这本书的设置 (api.md 旅书, 同行人与邀请): rename a member, leave, the
 * two-person flows for removing a member and deleting the book, and the
 * invite link. Every write is a change set, like everything else.
 */

const RESTORE_DAYS = 7

const active = (bookId: string) => bookMembers(bookId).filter((m) => m.status === 'active')

/** Claimed, active members: only they ask or say yes (backend `members.Voters`). */
const voters = (bookId: string) => active(bookId).filter((m) => m.claimed).length

function member(book: Book, id: unknown): Member | undefined {
  const realId = id === 'me' ? book.me : String(id)
  return db.members.find((m) => m.id === realId && m.book_id === book.id)
}

function updateMember(book: Book, m: Member, patch: Partial<Member>, join: string | null = null) {
  const next = bumped(m, patch, book.me)
  const cs = commit(book.id, [{ collection: 'members', id: m.id, action: 'update', before: m, after: next }], { join })
  return written(next, cs)
}

function updateBook(book: Book, patch: Partial<Book>) {
  const next = bumped(book, patch, book.me)
  const cs = commit(book.id, [{ collection: 'books', id: book.id, action: 'update', before: book, after: next }])
  // Like the backend, the answer never carries `deleted_at`: a deleted book answers with its last version.
  const { deleted_at: _deletedAt, ...shown } = viewBook(next)
  return written(shown, cs)
}

/** Deleted because its last claimed member left: only that account restores it, and is back in the book. */
function restoreAfterDeparture(book: Book, departed: string) {
  const m = db.members.find((x) => x.id === departed)
  if (!m || book.me !== departed) return apiError('not_found')
  db.lastDeparture.delete(book.id)
  const back = bumped(m, { status: 'active' as const }, departed)
  const next = bumped(book, { deleted_at: null }, departed)
  const cs = commit(book.id, [
    { collection: 'books', id: book.id, action: 'update', before: book, after: next },
    { collection: 'members', id: m.id, action: 'update', before: m, after: back },
  ])
  const { deleted_at: _deletedAt, ...shown } = viewBook(next)
  return written(shown, cs)
}

function writable(request: Request, bookId: unknown): { book: Book } | { error: Response } {
  const blocked = guardWrite(request)
  if (blocked) return { error: blocked }
  return guardBook(String(bookId), true)
}

const memberHandlers = [
  // Everyone in join order, including names that left or were removed (the overview lists active ones only).
  http.get(api('/books/:bookId/members'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    return paginate(
      request,
      [...bookMembers(r.book.id)].sort((a, b) => a.order - b.order),
      (m) => m.id,
    )
  }),

  http.patch(api('/books/:bookId/members/:memberId'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    const body = await readBody(request)
    // openapi NameInput: trimmed 1–20 code points, no controls, U+200B or bidi controls (lib/names).
    if (typeof body.name !== 'string' || nameProblem(body.name))
      return apiError('invalid_request', { fields: ['name'] })
    const name = trimName(body.name)
    return updateMember(r.book, m, { name }, request.headers.get('X-Change-Set'))
  }),

  // Leaving is never blocked; unsettled balances are only a warning on the page (product design §4.1).
  // The last claimed member leaving deletes the book in the same change set; only they restore it (0.7.0).
  http.post(api('/books/:bookId/members/me/leave'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const m = member(r.book, 'me')
    if (!m) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    const next = bumped(m, { status: 'left' as const, pending_removal: null }, r.book.me)
    const ops: OpRecord[] = [{ collection: 'members', id: m.id, action: 'update', before: m, after: next }]
    if (voters(r.book.id) === 1) {
      const deleted = bumped(r.book, { deleted_at: new Date().toISOString(), pending_deletion: null }, r.book.me)
      ops.push({ collection: 'books', id: r.book.id, action: 'update', before: r.book, after: deleted })
      db.lastDeparture.set(r.book.id, m.id)
    }
    return written(next, commit(r.book.id, ops))
  }),

  // Backend rules (companions.go): not yourself (403); a name nobody has claimed goes at once, with
  // no floor (0.7.0); for a claimed one, one request at a time (422), only claimed accounts count,
  // the target not counted, and at least 2 must remain (409).
  http.post(api('/books/:bookId/members/:memberId/removal'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m || m.status !== 'active') return apiError('not_found')
    if (m.id === r.book.me) return apiError('forbidden')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    if (!m.claimed) return updateMember(r.book, m, { status: 'removed', pending_removal: null })
    if (m.pending_removal) return apiError('rule_violation', { rule: 'pending_request_exists' })
    if (voters(r.book.id) - (m.claimed ? 1 : 0) < 2) return apiError('needs_second_approval')
    const pending = { requested_by_member_id: r.book.me, requested_at: new Date().toISOString() }
    return updateMember(r.book, m, { pending_removal: pending })
  }),

  // Anyone but the requester and the target says yes.
  http.post(api('/books/:bookId/members/:memberId/removal/approve'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m || m.status !== 'active') return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    if (!m.pending_removal) return apiError('rule_violation', { rule: 'no_pending_request' })
    if (m.pending_removal.requested_by_member_id === r.book.me || m.id === r.book.me)
      return apiError('needs_second_approval')
    return updateMember(r.book, m, { status: 'removed', pending_removal: null })
  }),

  // Only the requester takes it back; 204 with no body.
  http.delete(api('/books/:bookId/members/:memberId/removal'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m || m.status !== 'active') return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    if (!m.pending_removal) return apiError('rule_violation', { rule: 'no_pending_request' })
    if (m.pending_removal.requested_by_member_id !== r.book.me) return apiError('forbidden')
    const next = bumped(m, { pending_removal: null }, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'members', id: m.id, action: 'update', before: m, after: next }])
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]

const deletionHandlers = [
  // With one claimed account in the book it takes effect at once; otherwise it waits for a second person.
  http.post(api('/books/:bookId/deletion'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const conflict = guardVersion(request, r.book, true)
    if (conflict) return conflict
    if (r.book.pending_deletion) return apiError('rule_violation', { rule: 'pending_request_exists' })
    const now = new Date().toISOString()
    if (voters(r.book.id) === 1) return updateBook(r.book, { deleted_at: now })
    return updateBook(r.book, { pending_deletion: { requested_by_member_id: r.book.me, requested_at: now } })
  }),

  http.post(api('/books/:bookId/deletion/approve'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const conflict = guardVersion(request, r.book, true)
    if (conflict) return conflict
    if (!r.book.pending_deletion) return apiError('rule_violation', { rule: 'no_pending_request' })
    if (r.book.pending_deletion.requested_by_member_id === r.book.me) return apiError('needs_second_approval')
    return updateBook(r.book, { pending_deletion: null, deleted_at: new Date().toISOString() })
  }),

  // Before it takes effect: the requester cancels it (If-Match). Within 7 days after: restore (no If-Match).
  http.delete(api('/books/:bookId/deletion'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const book = findBook(String(params.bookId))
    if (!book) return apiError('not_found')
    if (book.deleted_at) {
      const until = Date.parse(book.deleted_at) + RESTORE_DAYS * 86_400_000
      if (until < Date.now()) return apiError('not_found')
      const departed = db.lastDeparture.get(book.id)
      if (departed) return restoreAfterDeparture(book, departed)
      return updateBook(book, { deleted_at: null })
    }
    const r = guardBook(book.id, true)
    if ('error' in r) return r.error
    const conflict = guardVersion(request, book, true)
    if (conflict) return conflict
    if (!book.pending_deletion) return apiError('rule_violation', { rule: 'no_pending_request' })
    if (book.pending_deletion.requested_by_member_id !== book.me) return apiError('forbidden')
    return updateBook(book, { pending_deletion: null })
  }),
]

const inviteHandlers = [
  // Not versioned and does not change the book's version (api.md); recorded in 动态 in the real backend.
  http.put(api('/books/:bookId/invite'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    if (typeof body.enabled !== 'boolean' || (body.rotate !== undefined && typeof body.rotate !== 'boolean')) {
      return apiError('invalid_request', { fields: ['enabled', 'rotate'] })
    }
    const old = db.invite.get(r.book.id) ?? { enabled: false, token: `invite-${newId()}` }
    const token = body.rotate === true ? `invite-${newId()}` : old.token
    db.invite.set(r.book.id, { enabled: body.enabled, token })
    const url = body.enabled ? `${globalThis.location?.origin ?? ''}/join/${token}` : null
    return HttpResponse.json({ enabled: body.enabled, url })
  }),
]

export const settingsHandlers = [...memberHandlers, ...deletionHandlers, ...inviteHandlers]
