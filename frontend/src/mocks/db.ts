/**
 * In-memory backend state for MSW. Mirrors the rules in architecture.md §4
 * closely enough for pages to be built against: versions, change sets with
 * real revert, soft delete into a trash, server-computed fields.
 */
import type {
  Book,
  BookListEntry,
  BookOverview,
  Booking,
  ChangeAction,
  ChangeSet,
  DayCheck,
  DaySummary,
  Item,
  Leg,
  Me,
  Member,
  Snapshot,
} from '@/api/types'
import { daysBetween, dateRange, todayIn } from '@/lib/time'
import { buildSampleTrip, SAMPLE, TIMEZONE } from './fixtures/sampleTrip'
import { newId, resetIds } from './ids'

export type Collection = 'items' | 'legs' | 'bookings' | 'members' | 'books'
type Entity = Item | Leg | Booking | Member | Book

interface UndoEntry {
  collection: Collection
  id: string
  /** null = the entity did not exist before (revert deletes it) */
  before: Entity | null
}

interface DayMeta {
  city: string | null
  title: string | null
  drift: number
  photo_id: string | null
}

interface TrashEntry {
  entity: Collection
  value: Entity
  deleted_at: string
}

export interface MockDb {
  loggedIn: boolean
  user: Me
  books: Book[]
  members: Member[]
  items: Item[]
  legs: Leg[]
  bookings: Booking[]
  dayMeta: Map<string, DayMeta>
  checks: Record<string, DayCheck[]>
  changeSets: ChangeSet[]
  undo: Map<string, UndoEntry[]>
  snapshots: Snapshot[]
  trash: TrashEntry[]
  invite: Map<string, { enabled: boolean; token: string }>
  inboxCount: number
  /** Booking ids whose next claim races with another member (once). */
  raceOnce: Set<string>
}

const dayKey = (bookId: string, date: string) => `${bookId}:${date}`

function seed(now: Date): MockDb {
  const today = todayIn(TIMEZONE, now)
  const trip = buildSampleTrip(today, now)
  const created = trip.members[0]?.created_at ?? now.toISOString()
  const book: Book = {
    id: SAMPLE.bookId,
    book_id: SAMPLE.bookId,
    version: 3,
    created_at: created,
    updated_at: created,
    title: '示例之旅',
    start_date: trip.startDate,
    end_date: trip.endDate,
    timezone: TIMEZONE,
    local_currency: 'JPY',
    settle_currency: 'CNY',
    cover_photo_id: null,
    archived: false,
    phase: 'before',
    baseline: null,
    me: SAMPLE.members.me,
  }
  const dayMeta = new Map<string, DayMeta>()
  for (const d of trip.days)
    dayMeta.set(dayKey(book.id, d.date), { city: d.city, title: d.title, drift: d.drift, photo_id: null })
  return {
    loggedIn: true,
    user: { id: SAMPLE.userId, display_name: '阿树', avatar_url: null, csrf_token: SAMPLE.csrfToken },
    books: [book],
    members: trip.members,
    items: trip.items,
    legs: trip.legs,
    bookings: trip.bookings,
    dayMeta,
    checks: trip.checks,
    changeSets: trip.changeSets,
    undo: new Map(),
    snapshots: trip.snapshots,
    trash: [],
    invite: new Map([[book.id, { enabled: true, token: SAMPLE.inviteToken }]]),
    inboxCount: 2,
    raceOnce: new Set([SAMPLE.raceBookingId]),
  }
}

export let db: MockDb = seed(new Date())

/** Fresh state. Tests call this in `beforeEach` (see src/test/setup.ts). */
export function resetDb(now: Date = new Date()): void {
  resetIds()
  db = seed(now)
}

// --- computed fields ---------------------------------------------------------

function phaseOf(book: Book): Book['phase'] {
  const today = todayIn(book.timezone)
  if (daysBetween(today, book.start_date) > 0) return 'before'
  if (daysBetween(book.end_date, today) > 0) return 'after'
  return 'during'
}

function baselineOf(book: Book): Book['baseline'] {
  const final = db.snapshots.find((s) => s.book_id === book.id && s.is_current_final)
  if (!final) return null
  const ai = db.changeSets
    .filter(
      (c) =>
        c.book_id === book.id && c.created_at > final.created_at && c.actor.via === 'mcp' && c.status === 'applied',
    )
    .reduce((n, c) => n + c.op_count, 0)
  return {
    snapshot_id: final.id,
    set_at: final.created_at,
    set_by_member_id: final.created_by_member_id,
    changes_since: final.diff_to_now,
    ai_changes_since: Math.min(ai, final.diff_to_now),
  }
}

export function viewBook(book: Book): Book {
  const me = db.members.find((m) => m.book_id === book.id && m.claimed && m.id === book.me)
  return { ...book, phase: phaseOf(book), baseline: baselineOf(book), me: me?.id ?? book.me }
}

export function findBook(bookId: string): Book | undefined {
  return db.books.find((b) => b.id === bookId)
}

export function bookMembers(bookId: string): Member[] {
  return db.members.filter((m) => m.book_id === bookId)
}

export function listEntry(book: Book): BookListEntry {
  const members = bookMembers(book.id).map(({ id, name, color, claimed, avatar_url }) => ({
    id,
    name,
    color,
    claimed,
    avatar_url,
  }))
  return { ...viewBook(book), members }
}

function stayFor(bookId: string, date: string): Item | undefined {
  return db.items.find(
    (i) => i.book_id === bookId && i.stay && i.stay.check_in_date <= date && date < i.stay.check_out_date,
  )
}

export function daySummary(bookId: string, date: string): DaySummary {
  const meta = db.dayMeta.get(dayKey(bookId, date))
  const stay = stayFor(bookId, date)
  return {
    date,
    city: meta?.city ?? null,
    title: meta?.title ?? null,
    stay_item_id: stay?.id ?? null,
    stay_title: stay?.place?.name ?? stay?.title ?? null,
    drift: meta?.drift ?? 0,
    photo_id: meta?.photo_id ?? null,
  }
}

export function setDayMeta(bookId: string, date: string, patch: Partial<DayMeta>): void {
  const key = dayKey(bookId, date)
  const old = db.dayMeta.get(key) ?? { city: null, title: null, drift: 0, photo_id: null }
  db.dayMeta.set(key, { ...old, ...patch })
}

export function overview(book: Book): BookOverview {
  const bookings = db.bookings.filter((b) => b.book_id === book.id && b.status !== 'dropped')
  return {
    book: viewBook(book),
    members: bookMembers(book.id),
    days: dateRange(book.start_date, book.end_date).map((d) => daySummary(book.id, d)),
    counts: {
      inbox: book.id === SAMPLE.bookId ? db.inboxCount : 0,
      bookings_todo: bookings.filter((b) => b.status === 'todo').length,
      bookings_total: bookings.length,
    },
  }
}

// --- writes ------------------------------------------------------------------

export function collection<T extends Entity>(name: Collection): T[] {
  return db[name] as T[]
}

function replaceIn(name: Collection, next: Entity | null, id: string): void {
  const list = collection<Entity>(name)
  const i = list.findIndex((e) => e.id === id)
  if (next === null) {
    if (i >= 0) list.splice(i, 1)
  } else if (i >= 0) list[i] = next
  else list.push(next)
}

export interface WriteOp {
  collection: Collection
  id: string
  action: ChangeAction
  title: string
  before: Entity | null
  after: Entity | null
}

/**
 * Apply writes as one change set and return its id. When `joinChangeSet` names
 * an existing set of the same book (the `X-Change-Set` request header), the
 * writes join it.
 */
export function commit(bookId: string, summary: string, ops: WriteOp[], joinChangeSet?: string | null): string {
  for (const op of ops) replaceIn(op.collection, op.after, op.id)
  const existing = joinChangeSet ? db.changeSets.find((c) => c.id === joinChangeSet && c.book_id === bookId) : undefined
  const undo: UndoEntry[] = ops.map((op) => ({ collection: op.collection, id: op.id, before: op.before }))
  if (existing) {
    existing.op_count += ops.length
    db.undo.set(existing.id, [...(db.undo.get(existing.id) ?? []), ...undo])
    return existing.id
  }
  const id = newId()
  db.changeSets.unshift({
    id,
    book_id: bookId,
    created_at: new Date().toISOString(),
    actor: {
      member_id: findBook(bookId)?.me ?? SAMPLE.members.me,
      via: 'web',
      ai_connection_id: null,
      client_name: null,
    },
    summary,
    status: 'applied',
    op_count: ops.length,
    pre_snapshot_id: null,
  })
  db.undo.set(id, undo)
  return id
}

/** Revert a change set as a new change set. Returns the new id, or null if nothing to revert. */
export function revert(bookId: string, changeSetId: string): string | null {
  const cs = db.changeSets.find((c) => c.id === changeSetId && c.book_id === bookId)
  const entries = db.undo.get(changeSetId)
  if (!cs || !entries) return null
  const ops: WriteOp[] = [...entries].reverse().map((u) => {
    const current = collection<Entity>(u.collection).find((e) => e.id === u.id) ?? null
    const restored = u.before
      ? { ...u.before, version: (current?.version ?? u.before.version) + 1, updated_at: new Date().toISOString() }
      : null
    return {
      collection: u.collection,
      id: u.id,
      action: u.before ? 'update' : 'delete',
      title: 'revert',
      before: current,
      after: restored as Entity | null,
    }
  })
  cs.status = 'reverted'
  return commit(bookId, 'revert', ops)
}

export function bumped<T extends Entity>(entity: T, patch: Partial<T>): T {
  return { ...entity, ...patch, version: entity.version + 1, updated_at: new Date().toISOString() }
}

export function moveToTrash(name: Collection, value: Entity): void {
  db.trash.push({ entity: name, value, deleted_at: new Date().toISOString() })
}
