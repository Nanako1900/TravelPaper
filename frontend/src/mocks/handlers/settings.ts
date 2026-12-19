import { HttpResponse, http } from 'msw'
import type { Book, Member } from '@/api/types'
import { bookMembers, bumped, commit, db, findBook, viewBook } from '../db'
import { api, apiError, guardBook, guardVersion, guardWrite, readBody, written } from '../http'
import { newId } from '../ids'

/**
 * 这本书的设置 (api.md 旅书, 同行人与邀请): rename a member, leave, the
 * two-person flows for removing a member and deleting the book, and the
 * invite link. Every write is a change set, like everything else.
 */

const RESTORE_DAYS = 7

const active = (bookId: string) => bookMembers(bookId).filter((m) => m.status === 'active')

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
  return written(viewBook(next), cs)
}

function writable(request: Request, bookId: unknown): { book: Book } | { error: Response } {
  const blocked = guardWrite(request)
  if (blocked) return { error: blocked }
  return guardBook(String(bookId), true)
}

const memberHandlers = [
  http.patch(api('/books/:bookId/members/:memberId'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    const body = await readBody(request)
    const name = typeof body.name === 'string' ? body.name.trim() : ''
    if (!name || name.length > 20) return apiError('invalid_request', { fields: ['name'] })
    return updateMember(r.book, m, { name }, request.headers.get('X-Change-Set'))
  }),

  // Leaving is never blocked; unsettled balances are only a warning on the page (product design §4.1).
  http.post(api('/books/:bookId/members/me/leave'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const m = member(r.book, 'me')
    if (!m) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    return updateMember(r.book, m, { status: 'left', pending_removal: null })
  }),

  http.post(api('/books/:bookId/members/:memberId/removal'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m || m.status !== 'active') return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    if (m.id === r.book.me) return apiError('rule_violation', { rule: 'remove_self' })
    if (active(r.book.id).length <= 2) return apiError('rule_violation', { rule: 'two_members_left' })
    if (m.pending_removal) return apiError('rule_violation', { rule: 'already_requested' })
    const pending = { requested_by_member_id: r.book.me, requested_at: new Date().toISOString() }
    return updateMember(r.book, m, { pending_removal: pending })
  }),

  http.post(api('/books/:bookId/members/:memberId/removal/approve'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m?.pending_removal) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    if (m.pending_removal.requested_by_member_id === r.book.me) return apiError('needs_second_approval')
    if (m.id === r.book.me) return apiError('forbidden')
    return updateMember(r.book, m, { status: 'removed', pending_removal: null })
  }),

  http.delete(api('/books/:bookId/members/:memberId/removal'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const m = member(r.book, params.memberId)
    if (!m?.pending_removal) return apiError('not_found')
    const conflict = guardVersion(request, m, true)
    if (conflict) return conflict
    return updateMember(r.book, m, { pending_removal: null })
  }),
]

const deletionHandlers = [
  // With one person in the book it takes effect at once; otherwise it waits for a second person.
  http.post(api('/books/:bookId/deletion'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const conflict = guardVersion(request, r.book, true)
    if (conflict) return conflict
    if (r.book.pending_deletion) return apiError('rule_violation', { rule: 'already_requested' })
    const now = new Date().toISOString()
    if (active(r.book.id).filter((m) => m.claimed).length <= 1) return updateBook(r.book, { deleted_at: now })
    return updateBook(r.book, { pending_deletion: { requested_by_member_id: r.book.me, requested_at: now } })
  }),

  http.post(api('/books/:bookId/deletion/approve'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    if (!r.book.pending_deletion) return apiError('not_found')
    const conflict = guardVersion(request, r.book, true)
    if (conflict) return conflict
    if (r.book.pending_deletion.requested_by_member_id === r.book.me) return apiError('needs_second_approval')
    return updateBook(r.book, { pending_deletion: null, deleted_at: new Date().toISOString() })
  }),

  // Before it takes effect: cancel the request (If-Match). Within 7 days after: restore (no If-Match).
  http.delete(api('/books/:bookId/deletion'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const book = findBook(String(params.bookId))
    if (!book) return apiError('not_found')
    if (book.deleted_at) {
      const until = Date.parse(book.deleted_at) + RESTORE_DAYS * 86_400_000
      if (until < Date.now()) return apiError('not_found')
      return updateBook(book, { deleted_at: null })
    }
    const r = guardBook(book.id, true)
    if ('error' in r) return r.error
    if (!book.pending_deletion) return apiError('not_found')
    const conflict = guardVersion(request, book, true)
    if (conflict) return conflict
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
