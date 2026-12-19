import { HttpResponse, http } from 'msw'
import type { Book, Member } from '@/api/types'
import { bookMembers, bumped, commit, db, type MockDb } from '../db'
import { SAMPLE } from '../fixtures/sampleTrip'
import { api, apiError, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'
import { scenario } from '../scenario'

/**
 * GET /invites/{token} and POST /invites/{token}/accept.
 *
 * The mock has one viewer (`db.user`). It counts as a member of a book when it
 * accepted that book's invite in this session, or when the book's `me` member
 * is claimed under the viewer's current name (the seed: 阿树 in 示例之旅).
 * Dev-login under another name makes the viewer a stranger to the book.
 * Keyed by the db object so `resetDb()` starts over.
 */
const joinedAs = new WeakMap<MockDb, Map<string, string>>()

function loggedIn(): boolean {
  return scenario() !== 'logged-out' && db.loggedIn
}

function viewerMember(book: Book): Member | undefined {
  const members = bookMembers(book.id)
  const accepted = joinedAs.get(db)?.get(book.id)
  if (accepted) return members.find((m) => m.id === accepted)
  const me = members.find((m) => m.id === book.me)
  return me?.claimed && me.name === db.user.display_name ? me : undefined
}

function bookForToken(token: unknown): Book | undefined {
  const entry = [...db.invite.entries()].find(([, v]) => v.token === token && v.enabled)
  return entry && db.books.find((b) => b.id === entry[0])
}

function inviter(book: Book): string {
  const members = bookMembers(book.id).filter((m) => m.claimed)
  const preferred = book.id === SAMPLE.bookId ? members.find((m) => m.id === SAMPLE.members.he) : undefined
  return (preferred ?? [...members].sort((a, b) => a.order - b.order)[0])?.name ?? ''
}

function cover(book: Book) {
  const active = bookMembers(book.id).filter((m) => m.status === 'active')
  const mine = loggedIn() ? viewerMember(book) : undefined
  return {
    title: book.title,
    start_date: book.start_date,
    end_date: book.end_date,
    invited_by: inviter(book),
    members: active.filter((m) => m.claimed).map(({ name, color }) => ({ name, color })),
    unclaimed: active.filter((m) => !m.claimed).map(({ id, name, color }) => ({ id, name, color })),
    my_book_id: mine ? book.id : null,
  }
}

/** AcceptInviteResult (contract v0.2). */
function accepted(m: Member) {
  return { book_id: m.book_id, member_id: m.id }
}

function recordJoin(book: Book, member: Member): void {
  const map = joinedAs.get(db) ?? new Map<string, string>()
  map.set(book.id, member.id)
  joinedAs.set(db, map)
  // `me` is computed per viewer on the real backend; the mock has one viewer.
  book.me = member.id
}

function claim(book: Book, memberId: string): Response {
  const member = bookMembers(book.id).find((m) => m.id === memberId && m.status === 'active')
  if (!member) return apiError('not_found')
  if (member.claimed) return apiError('rule_violation', { rule: 'member_already_claimed' })
  const next = bumped(member, { claimed: true, avatar_url: db.user.avatar_url }, member.id)
  const cs = commit(
    book.id,
    [{ collection: 'members', id: member.id, action: 'update', before: member, after: next }],
    {
      actor: { member_id: member.id, via: 'web', ai_connection_id: null, client_name: null },
    },
  )
  recordJoin(book, next)
  return written(accepted(next), cs)
}

function joinAsNew(book: Book): Response {
  const now = new Date().toISOString()
  const order = bookMembers(book.id).length + 1
  const id = newId()
  const m: Member = {
    id,
    book_id: book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: id,
    name: db.user.display_name.slice(0, 20),
    claimed: true,
    status: 'active',
    color: order - 1,
    avatar_url: db.user.avatar_url,
    order,
  }
  const cs = commit(book.id, [{ collection: 'members', id: m.id, action: 'create', before: null, after: m }], {
    actor: { member_id: m.id, via: 'web', ai_connection_id: null, client_name: null },
  })
  recordJoin(book, m)
  return written(accepted(m), cs, 201)
}

export const inviteHandlers = [
  // No login needed: the cover is what a stranger sees.
  http.get(api('/invites/:token'), async ({ params }) => {
    await latency()
    if (scenario() === 'error') return apiError('internal')
    const book = bookForToken(params.token)
    return book ? HttpResponse.json(cover(book)) : apiError('not_found')
  }),

  http.post(api('/invites/:token/accept'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const book = bookForToken(params.token)
    if (!book) return apiError('not_found')
    if (book.archived) return apiError('book_archived')
    const already = viewerMember(book)
    if (already) return HttpResponse.json(accepted(already))
    const body = await readBody(request)
    if (body.member_id !== undefined && typeof body.member_id !== 'string') {
      return apiError('invalid_request', { fields: ['member_id'] })
    }
    return typeof body.member_id === 'string' ? claim(book, body.member_id) : joinAsNew(book)
  }),
]
