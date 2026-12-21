/**
 * Candidates of an item (openapi 0.10.0, milestone 7): 2–6 options for a
 * stay, meal, ride or sight still being weighed. Every write checks the
 * item's version (If-Match) and answers with the whole item. Choosing copies
 * the option onto the item; cancelling puts the placeholder back; both unlink
 * a booking and keep it. Only the web's choose and cancel are used by the
 * pages; add, edit, remove and reorder are here for the contract's sake.
 */
import { http } from 'msw'
import type { Booking, Candidate, Item } from '@/api/types'
import { bumped, commit, db, type OpRecord } from '../db'
import { api, apiError, guardBook, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'

const MIN = 2
const MAX = 6
export const CANDIDATE_TYPES: Item['type'][] = ['stay', 'food', 'transport', 'sight']

/** What an undecided item showed before a choice, to put back on cancel. */
type Placeholder = Pick<Item, 'title' | 'place' | 'estimate' | 'estimate_per_person' | 'links' | 'note'>
const placeholders = new Map<string, Placeholder>()

/** The item fields a candidate brings with it when chosen. */
function adopt(item: Item, c: Candidate): Partial<Item> {
  return {
    title: c.name,
    place: c.place,
    estimate: c.estimate,
    estimate_per_person: c.estimate_per_person,
    links: c.links,
    note: c.note,
    stay: item.type === 'stay' ? c.stay : item.stay,
    transport: item.type === 'transport' ? c.transport : item.transport,
  }
}

/** Unlinks the item's booking, keeping it (choosing another one or cancelling). */
function unlinkBooking(item: Item, me: string): OpRecord[] {
  const b = db.bookings.find((x) => x.item_id === item.id)
  if (!b) return []
  return [
    { collection: 'bookings', id: b.id, action: 'update', before: b, after: bumped<Booking>(b, { item_id: null }, me) },
  ]
}

async function withItem(
  params: Record<string, unknown>,
  request: Request,
  write: (item: Item, me: string) => Promise<Partial<Item> | Response> | Partial<Item> | Response,
  extra: (item: Item, next: Item, me: string) => OpRecord[] = () => [],
): Promise<Response> {
  await latency()
  const blocked = guardWrite(request)
  if (blocked) return blocked
  const r = guardBook(String(params.bookId), true)
  if ('error' in r) return r.error
  const item = db.items.find((i) => i.id === params.itemId && i.book_id === r.book.id)
  if (!item) return apiError('not_found')
  const conflict = guardVersion(request, item, true)
  if (conflict) return conflict
  const patch = await write(item, r.book.me)
  if (patch instanceof Response) return patch
  const next = bumped(item, patch, r.book.me)
  const ops: OpRecord[] = [
    { collection: 'items', id: item.id, action: 'update', before: item, after: next },
    ...extra(item, next, r.book.me),
  ]
  const cs = commit(r.book.id, ops, { join: request.headers.get('X-Change-Set') })
  return written(db.items.find((i) => i.id === item.id) ?? next, cs)
}

/** A new candidate from a request body; null when it does not hold. */
export function readCandidate(raw: unknown): Candidate | null {
  if (!raw || typeof raw !== 'object') return null
  const v = raw as Record<string, unknown>
  const name = typeof v.name === 'string' ? v.name.trim() : ''
  if (!name || [...name].length > 80) return null
  return {
    id: newId(),
    name,
    place: (v.place as Candidate['place']) ?? null,
    estimate: (v.estimate as Candidate['estimate']) ?? null,
    estimate_per_person: v.estimate_per_person === true,
    links: Array.isArray(v.links) ? (v.links as Candidate['links']) : [],
    note: typeof v.note === 'string' ? v.note : null,
    stay: (v.stay as Candidate['stay']) ?? null,
    transport: (v.transport as Candidate['transport']) ?? null,
    photo_ids: [],
  }
}

const candidatesOf = (item: Item) => item.candidates ?? []

export const candidateHandlers = [
  http.post(api('/books/:bookId/items/:itemId/candidates'), ({ params, request }) =>
    withItem(params, request, async (item) => {
      const list = candidatesOf(item)
      if (list.length < MIN || list.length >= MAX) return apiError('rule_violation', { rule: 'candidate_limit' })
      const c = readCandidate(await readBody(request))
      if (!c) return apiError('invalid_request', { fields: ['name'] })
      return { candidates: [...list, c] }
    }),
  ),

  http.patch(api('/books/:bookId/items/:itemId/candidates/:candidateId'), ({ params, request }) =>
    withItem(params, request, async (item) => {
      const list = candidatesOf(item)
      const at = list.findIndex((c) => c.id === params.candidateId)
      const old = list[at]
      if (!old) return apiError('not_found')
      const body = await readBody(request)
      const next: Candidate = { ...old, ...(body as Partial<Candidate>), id: old.id, photo_ids: old.photo_ids }
      const candidates = list.map((c, k) => (k === at ? next : c))
      // A chosen candidate's changes go onto the item too.
      return item.chosen_candidate_id === old.id ? { candidates, ...adopt(item, next) } : { candidates }
    }),
  ),

  http.delete(api('/books/:bookId/items/:itemId/candidates/:candidateId'), ({ params, request }) =>
    withItem(params, request, (item) => {
      const list = candidatesOf(item)
      if (!list.some((c) => c.id === params.candidateId)) return apiError('not_found')
      if (item.chosen_candidate_id === params.candidateId)
        return apiError('rule_violation', { rule: 'candidate_selected' })
      if (list.length <= MIN) return apiError('rule_violation', { rule: 'candidate_limit' })
      return { candidates: list.filter((c) => c.id !== params.candidateId) }
    }),
  ),

  http.put(api('/books/:bookId/items/:itemId/candidates/order'), ({ params, request }) =>
    withItem(params, request, async (item) => {
      const list = candidatesOf(item)
      const ids = (await readBody(request)).candidate_ids
      const ok =
        Array.isArray(ids) &&
        ids.length === list.length &&
        new Set(ids).size === ids.length &&
        list.every((c) => ids.includes(c.id))
      if (!ok) return apiError('invalid_request', { fields: ['candidate_ids'] })
      return { candidates: ids.map((id) => list.find((c) => c.id === id) as Candidate) }
    }),
  ),

  // 定下 or 改选.
  http.put(api('/books/:bookId/items/:itemId/choice'), ({ params, request }) =>
    withItem(
      params,
      request,
      async (item) => {
        const id = (await readBody(request)).candidate_id
        const c = candidatesOf(item).find((x) => x.id === id)
        if (!c) return apiError('invalid_request', { fields: ['candidate_id'] })
        if (item.undecided) {
          const { title, place, estimate, estimate_per_person, links, note } = item
          placeholders.set(item.id, { title, place, estimate, estimate_per_person, links, note })
        }
        return { ...adopt(item, c), undecided: false, chosen_candidate_id: c.id, booking_id: null }
      },
      (before, _next, me) => (before.chosen_candidate_id ? unlinkBooking(before, me) : []),
    ),
  ),

  // 撤回决定: back to the placeholder, the list and its order kept.
  http.delete(api('/books/:bookId/items/:itemId/choice'), ({ params, request }) =>
    withItem(
      params,
      request,
      (item) => {
        if (!item.candidates || item.undecided) return apiError('invalid_request', { fields: ['candidate_id'] })
        const back = placeholders.get(item.id) ?? {
          title: item.title,
          place: null,
          estimate: null,
          estimate_per_person: false,
          links: [],
          note: null,
        }
        return { ...back, undecided: true, chosen_candidate_id: null, booking_id: null, cover_photo_id: null }
      },
      (before, _next, me) => unlinkBooking(before, me),
    ),
  ),
]
