import { HttpResponse, http } from 'msw'
import type { Item, Leg } from '@/api/types'
import { dateRange } from '@/lib/time'
import { bumped, collection, commit, db, daySummary, moveToTrash, setDayMeta, type MockDb, type WriteOp } from '../db'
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

// --- Day versions and revertible day edits ----------------------------------
// db.ts keeps day meta without a version and day edits outside the undo log.
// The contract gives Day a `version` (0 until first edited) checked by
// If-Match, and every write must be revertible. That state lives here, keyed
// on the current db object so resetDb() starts it fresh.

interface DayMetaSnapshot {
  city: string | null
  title: string | null
  photo_id: string | null
}

interface DayUndo {
  bookId: string
  date: string
  before: DayMetaSnapshot
  /** The day's version right after the edit; anything else means it changed since. */
  versionAfter: number
}

interface DayState {
  versions: Map<string, number>
  updatedBy: Map<string, string>
  /** change set id → the day as it was before that edit */
  undo: Map<string, DayUndo>
}

const dayStates = new WeakMap<MockDb, DayState>()

function dayState(): DayState {
  let s = dayStates.get(db)
  if (!s) {
    s = { versions: new Map(), updatedBy: new Map(), undo: new Map() }
    dayStates.set(db, s)
  }
  return s
}

const dayKey = (bookId: string, date: string) => `${bookId}:${date}`

/** The day as the contract returns it: the summary plus `version` and `updated_by_member_id`. */
function dayView(bookId: string, date: string) {
  const s = dayState()
  const key = dayKey(bookId, date)
  return {
    ...daySummary(bookId, date),
    version: s.versions.get(key) ?? 0,
    updated_by_member_id: s.updatedBy.get(key) ?? null,
  }
}

function writeDay(bookId: string, date: string, patch: Partial<DayMetaSnapshot>, by: string): DayMetaSnapshot {
  const { city, title, photo_id } = daySummary(bookId, date)
  setDayMeta(bookId, date, patch)
  const s = dayState()
  const key = dayKey(bookId, date)
  s.versions.set(key, (s.versions.get(key) ?? 0) + 1)
  s.updatedBy.set(key, by)
  return { city, title, photo_id }
}

function optionalText(v: unknown, max: number): string | null | undefined | false {
  if (v === undefined) return undefined
  if (v === null) return null
  if (typeof v !== 'string' || v.trim().length > max) return false
  return v.trim() || null
}

// --- Change sets --------------------------------------------------------------
// The server never writes sentences (AGENTS.md 红线 9): `summary` is null for
// web writes and reverts. db.commit() takes a string, so new sets are created
// with '' and then cleared; a set joined via X-Change-Set keeps its summary.

function record(bookId: string, ops: WriteOp[], joinChangeSet?: string | null): string {
  const id = commit(bookId, '', ops, joinChangeSet)
  const cs = db.changeSets.find((c) => c.id === id)
  // ASSUMPTION: ChangeSet.summary becomes `string | null` in the generated types.
  if (cs && cs.summary === '') (cs as { summary: string | null }).summary = null
  return id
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

/** Items carry `updated_by_member_id` (contract decision); the hand-written type does not have it yet. */
function editedBy<T extends Item>(item: T, memberId: string): T {
  return { ...item, updated_by_member_id: memberId } as T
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
      day: dayView(r.book.id, date),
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
    const conflict = guardVersion(request, dayView(r.book.id, date), true)
    if (conflict) return conflict
    const body = await readBody(request)
    const city = optionalText(body.city, 40)
    const title = optionalText(body.title, 80)
    if (city === false || title === false) return apiError('invalid_request', { fields: ['city', 'title'] })
    const patch: Partial<DayMetaSnapshot> = {}
    if (city !== undefined) patch.city = city
    if (title !== undefined) patch.title = title
    const before = writeDay(r.book.id, date, patch, r.book.me)
    const cs = record(r.book.id, [], request.headers.get('X-Change-Set'))
    const after = dayView(r.book.id, date)
    dayState().undo.set(cs, { bookId: r.book.id, date, before, versionAfter: after.version })
    return written(after, cs)
  }),

  // Reverting a day edit, answering with the contract's RevertResult. Any
  // other change set falls through to changes.ts.
  http.post(api('/books/:bookId/changes/:csId/revert'), ({ params, request }) => {
    const csId = String(params.csId)
    const entry = dayState().undo.get(csId)
    if (!entry || entry.bookId !== params.bookId) return undefined
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(entry.bookId, true)
    if ('error' in r) return r.error
    const op_id = `${csId}-0`
    if (dayView(entry.bookId, entry.date).version !== entry.versionAfter) {
      return HttpResponse.json({ change_set: null, results: [{ op_id, outcome: 'skipped', reason: 'changed_since' }] })
    }
    const original = db.changeSets.find((c) => c.id === csId)
    if (original) original.status = 'reverted'
    dayState().undo.delete(csId)
    const before = writeDay(entry.bookId, entry.date, entry.before, r.book.me)
    const cs = record(entry.bookId, [])
    const versionAfter = dayView(entry.bookId, entry.date).version
    dayState().undo.set(cs, { bookId: entry.bookId, date: entry.date, before, versionAfter })
    return written(
      {
        change_set: db.changeSets.find((c) => c.id === cs) ?? null,
        results: [{ op_id, outcome: 'reverted', reason: null }],
      },
      cs,
    )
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
    const created = editedBy(item, r.book.me)
    const cs = record(
      r.book.id,
      [{ collection: 'items', id: item.id, action: 'create', title, before: null, after: created }],
      request.headers.get('X-Change-Set'),
    )
    return written(created, cs, 201)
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
    const next = editedBy(bumped(item, patch), r.book.me)
    const cs = record(
      r.book.id,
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
    const cs = record(
      r.book.id,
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
    const next = editedBy(bumped(item, { date, sort }), r.book.me)
    const cs = record(
      r.book.id,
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
    if (body.mode !== undefined && !LEG_MODES.includes(String(body.mode)))
      return apiError('invalid_request', { fields: ['mode'] })
    const existing = db.legs.find(
      (l) => l.book_id === r.book.id && l.from_item_id === from && l.to_item_id === to && l.date === date,
    )
    // PUT is an upsert: If-Match is required when the leg already exists.
    const conflict = existing ? guardVersion(request, existing, true) : null
    if (conflict) return conflict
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
    const cs = record(
      r.book.id,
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
    const cs = record(
      leg.book_id,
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
    const cs = record(
      leg.book_id,
      [{ collection: 'legs', id: leg.id, action: 'delete', title: 'leg', before: leg, after: null }],
      request.headers.get('X-Change-Set'),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]
