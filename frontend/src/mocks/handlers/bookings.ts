import { HttpResponse, http } from 'msw'
import type { Book, Booking, Expense } from '@/api/types'
import { bookMembers, bumped, commit, db, moveToTrash, viewBook, type OpRecord } from '../db'
import { newExpenseDefaults } from '../expenseRules'
import { SAMPLE } from '../fixtures/sampleTrip'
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

function find(bookId: unknown, bookingId: unknown): Booking | undefined {
  return db.bookings.find((b) => b.id === bookingId && b.book_id === bookId)
}

/** Simulates another member acting first (used to demo the conflict state). */
function maybeRace(booking: Booking): void {
  if (!db.raceOnce.has(booking.id)) return
  db.raceOnce.delete(booking.id)
  const he = SAMPLE.members.he
  const next = bumped(booking, { assignee_member_id: he }, he)
  commit(
    booking.book_id,
    [{ collection: 'bookings', id: booking.id, action: 'update', before: booking, after: next }],
    {
      actor: { member_id: he, via: 'web', ai_connection_id: null, client_name: null },
    },
  )
}

type Action = 'claim' | 'unclaim' | 'mark-booked'

/** An undecided item can have legs but no booking (openapi ItemCreate.candidates). */
const onUndecided = (b: Booking) => db.items.some((i) => i.id === b.item_id && i.undecided)

/**
 * Milestone 2: mark-booked with `record_expense: true` records the paid amount
 * as an expense in the same change set (api.md), with the usual defaults:
 * paid by me, today, split among the item's participants (everyone when the
 * item names nobody), described with the booking's title.
 * ASSUMPTION: without a paid amount there is nothing to record → 422.
 */
function recordExpense(book: Book, booking: Booking): Expense | Response {
  if (!booking.paid || booking.paid.amount <= 0) return apiError('rule_violation', { rule: 'booking_payment_required' })
  const item = db.items.find((i) => i.id === booking.item_id)
  const fields = newExpenseDefaults(book, bookMembers(book.id), booking.paid)
  const now = new Date().toISOString()
  return {
    id: newId(),
    book_id: book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: book.me,
    ...fields,
    description: booking.title,
    category: item?.type ?? 'other',
    split: item?.participant_ids.length
      ? { mode: 'subset', parts: item.participant_ids.map((member_id) => ({ member_id })) }
      : fields.split,
    item_id: booking.item_id,
    booking_id: booking.id,
    effective: null,
    attachment_ids: [],
  }
}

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
  http.get(api('/books/:bookId/bookings'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    return paginate(
      request,
      db.bookings.filter((b) => b.book_id === r.book.id),
      (b) => b.id,
    )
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
      updated_by_member_id: r.book.me,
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
    if (onUndecided(b)) return apiError('rule_violation', { rule: 'item_undecided' })
    const cs = commit(r.book.id, [{ collection: 'bookings', id: b.id, action: 'create', before: null, after: b }], {
      join: request.headers.get('X-Change-Set'),
    })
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
    const next = bumped(b, pick(await readBody(request)), r.book.me)
    if (next.item_id !== b.item_id && onUndecided(next)) return apiError('rule_violation', { rule: 'item_undecided' })
    const cs = commit(r.book.id, [{ collection: 'bookings', id: b.id, action: 'update', before: b, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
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
    moveToTrash('bookings', b, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'bookings', id: b.id, action: 'delete', before: b, after: null }], {
      join: request.headers.get('X-Change-Set'),
    })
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
      const body = await readBody(request)
      const patch = applyAction(action, b, r.book.me, body)
      if (patch instanceof Response) return patch
      let next = bumped(b, patch, r.book.me)
      const ops: OpRecord[] = []
      if (action === 'mark-booked' && body.record_expense === true) {
        const recorded = recordExpense(viewBook(r.book), next)
        if (recorded instanceof Response) return recorded
        next = { ...next, expense_id: recorded.id }
        ops.push({ collection: 'expenses', id: recorded.id, action: 'create', before: null, after: recorded })
      }
      ops.unshift({ collection: 'bookings', id: b.id, action: 'update', before: b, after: next })
      const cs = commit(r.book.id, ops, { join: request.headers.get('X-Change-Set') })
      return written(next, cs)
    }),
  ),
]
