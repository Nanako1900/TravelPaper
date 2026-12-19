import { HttpResponse, http } from 'msw'
import type { Item, Leg } from '@/api/types'
import { dateRange } from '@/lib/time'
import { bumped, collection, commit, db, daySummary, moveToTrash, setDayMeta } from '../db'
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
    const body = await readBody(request)
    setDayMeta(r.book.id, String(params.date), pick(body, ['city', 'title', 'photo_id']))
    const cs = commit(r.book.id, 'update day', [], request.headers.get('X-Change-Set'))
    return written(daySummary(r.book.id, String(params.date)), cs)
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
      date,
      sort: `z${Date.now()}`,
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
    const cs = commit(
      r.book.id,
      'add item',
      [{ collection: 'items', id: item.id, action: 'create', title, before: null, after: item }],
      request.headers.get('X-Change-Set'),
    )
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
    const next = bumped(item, pick<Item>(await readBody(request), ITEM_FIELDS))
    const cs = commit(
      r.book.id,
      'update item',
      [{ collection: 'items', id: item.id, action: 'update', title: next.title, before: item, after: next }],
      request.headers.get('X-Change-Set'),
    )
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
    moveToTrash('items', item)
    const cs = commit(
      r.book.id,
      'delete item',
      [{ collection: 'items', id: item.id, action: 'delete', title: item.title, before: item, after: null }],
      request.headers.get('X-Change-Set'),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),

  http.post(api('/books/:bookId/items/:itemId/move'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const item = db.items.find((i) => i.id === params.itemId && i.book_id === r.book.id)
    if (!item) return apiError('not_found')
    const body = await readBody(request)
    const date = typeof body.date === 'string' && DATE.test(body.date) ? body.date : item.date
    const after = db.items.find((i) => i.id === body.after_item_id)
    const next = bumped(item, { date, sort: after ? `${after.sort}m` : 'a000' })
    const cs = commit(
      r.book.id,
      'move item',
      [{ collection: 'items', id: item.id, action: 'move', title: item.title, before: item, after: next }],
      request.headers.get('X-Change-Set'),
    )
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
    const existing = db.legs.find(
      (l) => l.book_id === r.book.id && l.from_item_id === from && l.to_item_id === to && l.date === date,
    )
    const now = new Date().toISOString()
    const next: Leg = existing
      ? bumped(existing, pick<Leg>(body, LEG_FIELDS))
      : {
          id: newId(),
          book_id: r.book.id,
          version: 1,
          created_at: now,
          updated_at: now,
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
    const cs = commit(
      r.book.id,
      'upsert leg',
      [
        {
          collection: 'legs',
          id: next.id,
          action: existing ? 'update' : 'create',
          title: 'leg',
          before: existing ?? null,
          after: next,
        },
      ],
      request.headers.get('X-Change-Set'),
    )
    return written(next, cs, existing ? 200 : 201)
  }),

  http.patch(api('/books/:bookId/legs/:legId'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const leg = collection<Leg>('legs').find((l) => l.id === params.legId && l.book_id === params.bookId)
    if (!leg) return apiError('not_found')
    const conflict = guardVersion(request, leg, true)
    if (conflict) return conflict
    const next = bumped(leg, pick<Leg>(await readBody(request), LEG_FIELDS))
    const cs = commit(
      leg.book_id,
      'update leg',
      [{ collection: 'legs', id: leg.id, action: 'update', title: 'leg', before: leg, after: next }],
      request.headers.get('X-Change-Set'),
    )
    return written(next, cs)
  }),

  http.delete(api('/books/:bookId/legs/:legId'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const leg = collection<Leg>('legs').find((l) => l.id === params.legId && l.book_id === params.bookId)
    if (!leg) return apiError('not_found')
    const conflict = guardVersion(request, leg, true)
    if (conflict) return conflict
    moveToTrash('legs', leg)
    const cs = commit(
      leg.book_id,
      'delete leg',
      [{ collection: 'legs', id: leg.id, action: 'delete', title: 'leg', before: leg, after: null }],
      request.headers.get('X-Change-Set'),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]
