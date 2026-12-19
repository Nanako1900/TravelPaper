import { HttpResponse, http } from 'msw'
import type { Booking } from '@/api/types'
import { bumped, commit, db, moveToTrash } from '../db'
import { SAMPLE } from '../fixtures/sampleTrip'
import { api, apiError, guardBook, guardSession, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'

const FIELDS = [
  'title',
  'item_id',
  'assignee_member_id',
  'due_date',
  'status',
  'paid',
  'free_cancel_until',
  'confirmation_no',
  'note',
]

function pick(body: Record<string, unknown>): Partial<Booking> {
  return Object.fromEntries(Object.entries(body).filter(([k]) => FIELDS.includes(k))) as Partial<Booking>
}

/** Who wrote it last. ASSUMPTION: entities will carry `updated_by_member_id` (contract decision 2026-12-19). */
function by(patch: Partial<Booking>, memberId: string): Partial<Booking> {
  return { ...patch, updated_by_member_id: memberId } as Partial<Booking>
}

/** The server writes the summary of a web save; the mock writes it in Chinese like the UI. */
const summaries = {
  claim: (t: string) => `认领了「${t}」`,
  unclaim: (t: string) => `放弃认领「${t}」`,
  'mark-booked': (t: string) => `把「${t}」标为已订`,
  add: (t: string) => `加了预订「${t}」`,
  update: (t: string) => `改了预订「${t}」`,
  drop: (t: string) => `把「${t}」标为不用了`,
  delete: (t: string) => `删了预订「${t}」`,
}

function find(bookId: unknown, bookingId: unknown): Booking | undefined {
  return db.bookings.find((b) => b.id === bookingId && b.book_id === bookId)
}

/** Simulates another member acting first (used to demo the conflict state). */
function maybeRace(booking: Booking): void {
  if (!db.raceOnce.has(booking.id)) return
  db.raceOnce.delete(booking.id)
  const next = bumped(booking, by({ assignee_member_id: SAMPLE.members.he }, SAMPLE.members.he))
  commit(booking.book_id, summaries.claim(booking.title), [
    { collection: 'bookings', id: booking.id, action: 'update', title: booking.title, before: booking, after: next },
  ])
}

type Action = 'claim' | 'unclaim' | 'mark-booked'

function applyAction(
  action: Action,
  b: Booking,
  me: string,
  body: Record<string, unknown>,
): Partial<Booking> | Response {
  switch (action) {
    case 'claim':
      return { assignee_member_id: me }
    case 'unclaim':
      return b.assignee_member_id === me ? { assignee_member_id: null } : apiError('forbidden')
    case 'mark-booked':
      return { status: 'booked', assignee_member_id: b.assignee_member_id ?? me, ...pick(body) }
  }
}

export const bookingHandlers = [
  http.get(api('/books/:bookId/bookings'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    return HttpResponse.json({ items: db.bookings.filter((b) => b.book_id === r.book.id), next_cursor: null })
  }),

  http.post(api('/books/:bookId/bookings'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const title = typeof body.title === 'string' ? body.title.trim() : ''
    if (!title) return apiError('invalid_request', { fields: ['title'] })
    const now = new Date().toISOString()
    const b: Booking = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      title,
      item_id: null,
      assignee_member_id: null,
      due_date: null,
      status: 'todo',
      paid: null,
      free_cancel_until: null,
      confirmation_no: null,
      note: null,
      expense_id: null,
      ...pick(body),
    }
    const cs = commit(
      r.book.id,
      summaries.add(title),
      [{ collection: 'bookings', id: b.id, action: 'create', title, before: null, after: b }],
      request.headers.get('X-Change-Set'),
    )
    return written(b, cs, 201)
  }),

  http.patch(api('/books/:bookId/bookings/:bookingId'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const b = find(r.book.id, params.bookingId)
    if (!b) return apiError('not_found')
    const conflict = guardVersion(request, b, true)
    if (conflict) return conflict
    const next = bumped(b, by(pick(await readBody(request)), r.book.me))
    const dropped = next.status === 'dropped' && b.status !== 'dropped'
    const cs = commit(
      r.book.id,
      (dropped ? summaries.drop : summaries.update)(b.title),
      [{ collection: 'bookings', id: b.id, action: 'update', title: b.title, before: b, after: next }],
      request.headers.get('X-Change-Set'),
    )
    return written(next, cs)
  }),

  http.delete(api('/books/:bookId/bookings/:bookingId'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const b = find(r.book.id, params.bookingId)
    if (!b) return apiError('not_found')
    const conflict = guardVersion(request, b, true)
    if (conflict) return conflict
    moveToTrash('bookings', b)
    const cs = commit(
      r.book.id,
      summaries.delete(b.title),
      [{ collection: 'bookings', id: b.id, action: 'delete', title: b.title, before: b, after: null }],
      request.headers.get('X-Change-Set'),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),

  ...(['claim', 'unclaim', 'mark-booked'] as const).map((action) =>
    http.post(api(`/books/:bookId/bookings/:bookingId/${action}`), async ({ params, request }) => {
      await latency()
      const blocked = guardWrite(request)
      if (blocked) return blocked
      const r = guardBook(String(params.bookId), true)
      if ('error' in r) return r.error
      const found = find(r.book.id, params.bookingId)
      if (!found) return apiError('not_found')
      if (action === 'claim') maybeRace(found)
      const b = find(r.book.id, params.bookingId) as Booking
      const conflict = guardVersion(request, b, false)
      if (conflict) return conflict
      const patch = applyAction(action, b, r.book.me, await readBody(request))
      if (patch instanceof Response) return patch
      const next = bumped(b, by(patch, r.book.me))
      const cs = commit(
        r.book.id,
        summaries[action](b.title),
        [{ collection: 'bookings', id: b.id, action: 'update', title: b.title, before: b, after: next }],
        request.headers.get('X-Change-Set'),
      )
      return written(next, cs)
    }),
  ),
]
