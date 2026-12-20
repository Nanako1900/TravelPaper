import { HttpResponse, http } from 'msw'
import type { Item, Leg } from '@/api/types'
import { dateRange } from '@/lib/time'
import {
  bumped,
  collection,
  commit,
  dayRecord,
  db,
  daySummary,
  moveToTrash,
  type DayRecord,
  type OpRecord,
} from '../db'
import { api, apiError, guardBook, guardSession, guardVersion, guardWrite, latency, readBody, written } from '../http'
import { newId } from '../ids'

const DATE = /^\d{4}-\d{2}-\d{2}$/
const ITEM_FIELDS = [
  'time',
  'title',
  'type',
  'note',
  'links',
  'place',
  'estimate',
  'estimate_per_person',
  'participant_ids',
  'needs_booking',
  'highlight',
  'transport',
  'stay',
  'cover_photo_id',
]
const LEG_FIELDS = ['mode', 'minutes', 'cost', 'cost_per_person', 'note', 'maps_url']

const LEG_MODES = ['walk', 'subway', 'jr', 'shinkansen', 'bus', 'taxi', 'other']

function optionalText(v: unknown, max: number): string | null | undefined | false {
  if (v === undefined) return undefined
  if (v === null) return null
  if (typeof v !== 'string' || v.trim().length > max) return false
  return v.trim() || null
}

// --- Sort keys ----------------------------------------------------------------
// A key strictly between `a` and `b` (b = null: no upper bound), so moves never
// tie with a neighbour and a revert puts the old key back where it was.

const DIGITS = '0123456789abcdefghijklmnopqrstuvwxyz'

export function sortBetween(a: string, b: string | null): string {
  let out = ''
  let upper = b
  for (let i = 0; ; i++) {
    const lo = i < a.length ? DIGITS.indexOf(a.charAt(i)) : 0
    const hi = upper !== null && i < upper.length ? DIGITS.indexOf(upper.charAt(i)) : DIGITS.length
    if (hi - lo > 1) return out + DIGITS.charAt(Math.floor((lo + hi) / 2))
    out += DIGITS.charAt(lo)
    if (hi - lo === 1) upper = null
  }
}

const clockOf = (t: Item['time']): string | null => (t.kind === 'exact' || t.kind === 'range' ? t.start : null)

/**
 * Contract: on create, a timed item goes before the first item of the day that
 * starts later; an untimed one goes last. Later time edits do not move it.
 */
function placeNew(day: Item[], time: Item['time']): string {
  const start = clockOf(time)
  const at = start === null ? -1 : day.findIndex((i) => (clockOf(i.time) ?? '') > start)
  if (at < 0) return sortBetween(day.at(-1)?.sort ?? '', null)
  return sortBetween(day[at - 1]?.sort ?? '', day[at]?.sort ?? null)
}

function pick<T>(body: Record<string, unknown>, keys: string[]): Partial<T> {
  return Object.fromEntries(Object.entries(body).filter(([k]) => keys.includes(k))) as Partial<T>
}

function itemsOn(bookId: string, date: string): Item[] {
  return db.items.filter((i) => i.book_id === bookId && i.date === date).sort((a, b) => a.sort.localeCompare(b.sort))
}

export const itineraryHandlers = [
  http.get(api('/books/:bookId/days'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const items = dateRange(r.book.start_date, r.book.end_date).map((d) => daySummary(r.book.id, d))
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.get(api('/books/:bookId/days/:date'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const date = String(params.date)
    if (!DATE.test(date) || date < r.book.start_date || date > r.book.end_date) return apiError('not_found')
    return HttpResponse.json({
      day: daySummary(r.book.id, date),
      items: itemsOn(r.book.id, date),
      legs: db.legs.filter((l) => l.book_id === r.book.id && l.date === date),
      checks: db.checks[date] ?? [],
    })
  }),

  http.patch(api('/books/:bookId/days/:date'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const date = String(params.date)
    if (!DATE.test(date) || date < r.book.start_date || date > r.book.end_date) return apiError('not_found')
    const conflict = guardVersion(request, daySummary(r.book.id, date), true)
    if (conflict) return conflict
    const body = await readBody(request)
    const city = optionalText(body.city, 40)
    const title = optionalText(body.title, 80)
    if (city === false || title === false) return apiError('invalid_request', { fields: ['city', 'title'] })
    const patch: Partial<Pick<DayRecord, 'city' | 'title' | 'photo_id'>> = {}
    if (city !== undefined) patch.city = city
    if (title !== undefined) patch.title = title
    // The day's main 配图: one of its own pictures, or null for the earliest (openapi Day.photo_id).
    if ('photo_id' in body) {
      const ok = body.photo_id === null || (daySummary(r.book.id, date).photo_ids ?? []).includes(String(body.photo_id))
      if (!ok) return apiError('invalid_request', { fields: ['photo_id'] })
      patch.photo_id = body.photo_id as string | null
    }
    // A day edit is an operation like any other (entity `day`, no id, its date),
    // so 动态 can word it and every undo goes through the same revert.
    const before = dayRecord(r.book.id, date)
    const after = bumped(before, patch, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'days', id: before.id, action: 'update', before, after }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(daySummary(r.book.id, date), cs)
  }),

  http.post(api('/books/:bookId/items'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const title = typeof body.title === 'string' ? body.title.trim() : ''
    const date = String(body.date ?? '')
    if (!title || title.length > 80 || !DATE.test(date))
      return apiError('invalid_request', { fields: ['title', 'date'] })
    const now = new Date().toISOString()
    const item: Item = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: r.book.me,
      date,
      sort: '',
      time: { kind: 'none' },
      title,
      type: 'other',
      note: null,
      links: [],
      place: null,
      estimate: null,
      estimate_per_person: false,
      participant_ids: [],
      needs_booking: false,
      highlight: false,
      transport: null,
      stay: null,
      cover_photo_id: null,
      booking_id: null,
      attachment_ids: [],
      ...pick<Item>(body, ITEM_FIELDS),
    }
    item.sort = placeNew(itemsOn(r.book.id, date), item.time)
    const cs = commit(r.book.id, [{ collection: 'items', id: item.id, action: 'create', before: null, after: item }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(item, cs, 201)
  }),

  http.get(api('/books/:bookId/items/:itemId'), ({ params }) => {
    const blocked = guardSession()
    if (blocked) return blocked
    const item = db.items.find((i) => i.id === params.itemId && i.book_id === params.bookId)
    return item ? HttpResponse.json(item) : apiError('not_found')
  }),

  http.patch(api('/books/:bookId/items/:itemId'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const item = db.items.find((i) => i.id === params.itemId && i.book_id === r.book.id)
    if (!item) return apiError('not_found')
    const conflict = guardVersion(request, item, true)
    if (conflict) return conflict
    const patch = pick<Item>(await readBody(request), ITEM_FIELDS)
    if ('title' in patch && (typeof patch.title !== 'string' || !patch.title.trim() || patch.title.length > 80))
      return apiError('invalid_request', { fields: ['title'] })
    const next = bumped(item, patch, r.book.me)
    // Like the backend (itinerary/details.go): transport details only on a transport, stay only on a stay.
    if ((next.transport && next.type !== 'transport') || (next.stay && next.type !== 'stay'))
      return apiError('rule_violation', { rule: 'item_type_details_mismatch' })
    const cs = commit(r.book.id, [{ collection: 'items', id: item.id, action: 'update', before: item, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(next, cs)
  }),

  http.delete(api('/books/:bookId/items/:itemId'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const item = db.items.find((i) => i.id === params.itemId && i.book_id === r.book.id)
    if (!item) return apiError('not_found')
    const conflict = guardVersion(request, item, true)
    if (conflict) return conflict
    moveToTrash('items', item, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'items', id: item.id, action: 'delete', before: item, after: null }], {
      join: request.headers.get('X-Change-Set'),
    })
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),

  http.post(api('/books/:bookId/items/:itemId/move'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const item = db.items.find((i) => i.id === params.itemId && i.book_id === r.book.id)
    if (!item) return apiError('not_found')
    const conflict = guardVersion(request, item, true)
    if (conflict) return conflict
    const body = await readBody(request)
    const date = typeof body.date === 'string' && DATE.test(body.date) ? body.date : item.date
    if (date < r.book.start_date || date > r.book.end_date) return apiError('invalid_request', { fields: ['date'] })
    const others = itemsOn(r.book.id, date).filter((i) => i.id !== item.id)
    const afterId = body.after_item_id ?? null
    const at = afterId === null ? -1 : others.findIndex((i) => i.id === afterId)
    if (afterId !== null && at < 0) return apiError('invalid_request', { fields: ['after_item_id'] })
    const sort = sortBetween(others[at]?.sort ?? '', others[at + 1]?.sort ?? null)
    const next = bumped(item, { date, sort }, r.book.me)
    const cs = commit(r.book.id, [{ collection: 'items', id: item.id, action: 'move', before: item, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(next, cs)
  }),

  http.put(api('/books/:bookId/legs'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const from = (body.from_item_id as string | null | undefined) ?? null
    const to = (body.to_item_id as string | null | undefined) ?? null
    const date = String(body.date ?? '')
    if (!DATE.test(date)) return apiError('invalid_request', { fields: ['date'] })
    // PUT needs `mode` even on updates (backend legs.go).
    if (!LEG_MODES.includes(String(body.mode))) return apiError('invalid_request', { fields: ['mode'] })
    const legId = body.leg_id
    if (legId !== undefined && typeof legId !== 'string') return apiError('invalid_request', { fields: ['leg_id'] })
    const existing = db.legs.find(
      (l) => l.book_id === r.book.id && l.from_item_id === from && l.to_item_id === to && l.date === date,
    )
    // PUT is an upsert: If-Match is required when the leg already exists. `leg_id` names the leg
    // the person saw: another one on the same ends is a 409 with the current leg; none is a 404.
    const conflict = existing ? guardVersion(request, existing, true) : null
    if (conflict) return conflict
    if (existing && legId !== undefined && legId !== existing.id)
      return apiError('version_conflict', { current: existing })
    if (!existing && (legId !== undefined || request.headers.get('If-Match'))) return apiError('not_found')
    const now = new Date().toISOString()
    const next: Leg = existing
      ? bumped(existing, pick<Leg>(body, LEG_FIELDS), r.book.me)
      : {
          id: newId(),
          book_id: r.book.id,
          version: 1,
          created_at: now,
          updated_at: now,
          updated_by_member_id: r.book.me,
          date,
          from_item_id: from,
          to_item_id: to,
          mode: 'other',
          minutes: null,
          cost: null,
          cost_per_person: false,
          note: null,
          maps_url: null,
          ...pick<Leg>(body, LEG_FIELDS),
        }
    const op: OpRecord = {
      collection: 'legs',
      id: next.id,
      action: existing ? 'update' : 'create',
      before: existing ?? null,
      after: next,
    }
    const cs = commit(r.book.id, [op], { join: request.headers.get('X-Change-Set') })
    return written(next, cs, existing ? 200 : 201)
  }),

  http.patch(api('/books/:bookId/legs/:legId'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const leg = collection<Leg>('legs').find((l) => l.id === params.legId && l.book_id === params.bookId)
    if (!leg) return apiError('not_found')
    const conflict = guardVersion(request, leg, true)
    if (conflict) return conflict
    const by = db.books.find((b) => b.id === leg.book_id)?.me ?? null
    const next = bumped(leg, pick<Leg>(await readBody(request), LEG_FIELDS), by ?? leg.updated_by_member_id)
    const cs = commit(leg.book_id, [{ collection: 'legs', id: leg.id, action: 'update', before: leg, after: next }], {
      join: request.headers.get('X-Change-Set'),
    })
    return written(next, cs)
  }),

  http.delete(api('/books/:bookId/legs/:legId'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const leg = collection<Leg>('legs').find((l) => l.id === params.legId && l.book_id === params.bookId)
    if (!leg) return apiError('not_found')
    const conflict = guardVersion(request, leg, true)
    if (conflict) return conflict
    moveToTrash('legs', leg, db.books.find((b) => b.id === leg.book_id)?.me ?? null)
    const cs = commit(leg.book_id, [{ collection: 'legs', id: leg.id, action: 'delete', before: leg, after: null }], {
      join: request.headers.get('X-Change-Set'),
    })
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]
