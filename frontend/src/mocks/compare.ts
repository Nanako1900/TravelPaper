/**
 * Snapshots and comparisons for the mock backend (architecture.md §4.5), as
 * pure functions over a MockDb passed in — db.ts calls them while seeding.
 *
 *  - A snapshot's content is the book's items, legs, bookings, expenses,
 *    days' own fields (city, title, 配图) and pages at that moment. Snapshots made at runtime copy the current state; the
 *    fixture's are rebuilt by undoing, newest first, every change set made
 *    after them (`stateAt`).
 *  - A comparison matches the two sides by entity id: only in the newer side
 *    is `add`, only in the older is `remove`, in both but different is
 *    `modify` (or `move` when only the date or the order changed). Each
 *    difference names the latest change set that touched that thing.
 */
import type {
  CompareChangeSet,
  CompareEntity,
  CompareEntryView,
  CompareResult,
  CompareSectionView,
} from '@/api/history.types'
import type { Actor, Booking, Expense, FieldChange, Item, Leg, Member, Page } from '@/api/types'
import { memberBalances, rateMap } from '@/features/ledger/engine'
import type { Collection, DayRecord, Entity, MockDb } from './db'
import type { StoredChangeSet } from './fixtures/sampleChanges'

export interface SnapshotContent {
  items: Item[]
  legs: Leg[]
  bookings: Booking[]
  expenses: Expense[]
  /** Every day that was ever edited (a day never edited has no record: all its fields are empty). */
  days: DayRecord[]
  pages: Page[]
}

export type ContentKey = keyof SnapshotContent
export const CONTENT_KEYS: ContentKey[] = ['items', 'legs', 'bookings', 'expenses', 'days', 'pages']

const ENTITY: Record<ContentKey, CompareEntity> = {
  items: 'item',
  legs: 'leg',
  bookings: 'booking',
  expenses: 'expense',
  days: 'day',
  pages: 'page',
}

/** Never compared: bookkeeping, and fields the server computes. */
const SKIP = new Set([
  'id',
  'book_id',
  'version',
  'created_at',
  'updated_at',
  'updated_by_member_id',
  'booking_id',
  'attachment_ids',
  'effective',
])
const MOVE_FIELDS = new Set(['date', 'sort'])

const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T

export const isContentKey = (c: Collection): c is ContentKey => (CONTENT_KEYS as string[]).includes(c)

/** The book's content right now, copied. */
/** A day's own fields as stored (mock key `book_id:date`, like db.ts). */
function daysOf(d: MockDb, bookId: string): DayRecord[] {
  return [...d.dayMeta.entries()]
    .filter(([key]) => key.startsWith(`${bookId}:`))
    .map(([key, m]) => ({
      id: key,
      book_id: bookId,
      version: m.version,
      created_at: '',
      updated_at: '',
      updated_by_member_id: m.updated_by_member_id ?? '',
      date: key.slice(bookId.length + 1),
      city: m.city,
      title: m.title,
      photo_id: m.photo_id,
    }))
}

/** A day nobody edited: what a missing record stands for. */
const blankDay = (bookId: string, date: string): DayRecord => ({
  id: `${bookId}:${date}`,
  book_id: bookId,
  version: 0,
  created_at: '',
  updated_at: '',
  updated_by_member_id: '',
  date,
  city: null,
  title: null,
  photo_id: null,
})

export function captureState(d: MockDb, bookId: string): SnapshotContent {
  return {
    items: clone(d.items.filter((e) => e.book_id === bookId)),
    legs: clone(d.legs.filter((e) => e.book_id === bookId)),
    bookings: clone(d.bookings.filter((e) => e.book_id === bookId)),
    expenses: clone(d.expenses.filter((e) => e.book_id === bookId)),
    days: clone(daysOf(d, bookId)),
    pages: clone(d.pages.filter((e) => e.book_id === bookId)),
  }
}

/** Change sets of the book that were written (they have operations), newest first. */
function writtenSets(d: MockDb, bookId: string): StoredChangeSet[] {
  return d.changeSets
    .filter((c) => c.book_id === bookId && d.ops.has(c.id))
    .sort((a, b) =>
      a.created_at !== b.created_at
        ? b.created_at.localeCompare(a.created_at)
        : d.changeSets.indexOf(a) - d.changeSets.indexOf(b),
    )
}

/** The book as it was at `at`: today's content with every later change set undone. */
export function stateAt(d: MockDb, bookId: string, at: string): SnapshotContent {
  const state = captureState(d, bookId)
  for (const cs of writtenSets(d, bookId).filter((c) => c.created_at > at)) {
    for (const op of [...(d.ops.get(cs.id) ?? [])].reverse()) {
      if (!isContentKey(op.collection)) continue
      const list = state[op.collection] as Entity[]
      const i = list.findIndex((e) => e.id === op.id)
      if (i >= 0) list.splice(i, 1)
      if (op.before) list.push(clone(op.before))
    }
  }
  return state
}

/** Fill in the stored content of snapshots that have none yet (the fixture's). */
export function materializeSnapshots(d: MockDb): void {
  for (const s of d.snapshots) {
    if (!d.snapshotContents.has(s.id)) d.snapshotContents.set(s.id, stateAt(d, s.book_id, s.created_at))
  }
}

function fieldsBetween(before: Entity, after: Entity): FieldChange[] {
  const b = before as unknown as Record<string, unknown>
  const a = after as unknown as Record<string, unknown>
  return [...new Set([...Object.keys(b), ...Object.keys(a)])]
    .filter((k) => !SKIP.has(k) && JSON.stringify(b[k] ?? null) !== JSON.stringify(a[k] ?? null))
    .map((name) => ({ name, before: b[name] ?? null, after: a[name] ?? null }))
}

function titleOf(e: Entity): string | null {
  if ('title' in e && typeof e.title === 'string') return e.title
  if ('description' in e) return e.description
  return null
}

/** Someone else's personal expense never shows, not in a comparison either. */
function visible(e: Entity, key: ContentKey, viewer: string): boolean {
  if (key !== 'expenses') return true
  const x = e as Expense
  return x.split.mode !== 'personal' || x.payers[0]?.member_id === viewer
}

interface Side {
  content: SnapshotContent
  /** When this side was taken; null = now. */
  at: string | null
}

/** Who made the difference: the latest change set between the two sides that touched it. */
function attribution(d: MockDb, bookId: string, from: Side, to: Side) {
  const latest = new Map<string, StoredChangeSet>()
  const sets = writtenSets(d, bookId).filter(
    (c) => from.at !== null && c.created_at > from.at && (to.at === null || c.created_at <= to.at),
  )
  for (const cs of [...sets].reverse()) {
    for (const op of d.ops.get(cs.id) ?? []) latest.set(`${op.collection}:${op.id}`, cs)
  }
  return latest
}

function entriesOf(
  key: ContentKey,
  from: Side,
  to: Side,
  viewer: string,
): Omit<CompareEntryView, 'change_set_id' | 'actor'>[] {
  const older = new Map((from.content[key] as Entity[]).filter((e) => visible(e, key, viewer)).map((e) => [e.id, e]))
  const newer = new Map((to.content[key] as Entity[]).filter((e) => visible(e, key, viewer)).map((e) => [e.id, e]))
  const ids = [...new Set([...older.keys(), ...newer.keys()])]
  return ids.flatMap((id) => {
    // A day is always there: a missing record is a day with empty fields.
    const blank = () => {
      const day = (older.get(id) ?? newer.get(id)) as DayRecord
      return blankDay(day.book_id, day.date)
    }
    const b = older.get(id) ?? (key === 'days' ? blank() : null)
    const a = newer.get(id) ?? (key === 'days' ? blank() : null)
    const fields = b && a ? fieldsBetween(b, a) : []
    if (b && a && fields.length === 0) return []
    const kind = !b ? 'add' : !a ? 'remove' : fields.every((f) => MOVE_FIELDS.has(f.name)) ? 'move' : 'modify'
    const thing = (a ?? b) as Entity
    const date = key === 'items' || key === 'legs' || key === 'days' ? (thing as Item | Leg | DayRecord).date : null
    return [
      {
        id: key === 'days' ? `day:${date}` : `${ENTITY[key]}:${id}`,
        entity: ENTITY[key],
        entity_id: key === 'days' ? null : id,
        date,
        kind,
        title: titleOf(thing),
        fields,
        now_version: to.at === null && a ? a.version : null,
      } as const,
    ]
  })
}

function sectionKey(e: Pick<CompareEntryView, 'entity' | 'date'>): string {
  if (e.entity === 'booking') return 'bookings'
  if (e.entity === 'expense') return 'ledger'
  if (e.entity === 'page') return 'pages'
  return e.date ?? 'bookings'
}

const SECTION_ORDER = ['bookings', 'ledger', 'pages']

function sectionRank(key: string): string {
  const i = SECTION_ORDER.indexOf(key)
  return i < 0 ? `0${key}` : `1${i}`
}

function balanceEffects(d: MockDb, bookId: string, from: Side, to: Side, viewer: string) {
  const book = d.books.find((b) => b.id === bookId)
  if (!book) return []
  const members: Member[] = d.members.filter((m) => m.book_id === bookId)
  const common = {
    members,
    settle: book.settle_currency,
    rates: rateMap(d.rates.filter((r) => r.book_id === bookId)),
    transfers: d.transfers.filter((t) => t.book_id === bookId),
  }
  const shared = (c: SnapshotContent) =>
    c.expenses.filter((e) => e.split.mode !== 'personal' && visible(e, 'expenses', viewer))
  const before = memberBalances({ ...common, expenses: shared(from.content) })
  const after = memberBalances({ ...common, expenses: shared(to.content) })
  return after
    .map((a) => ({
      member_id: a.member_id,
      delta: a.net - (before.find((b) => b.member_id === a.member_id)?.net ?? 0),
    }))
    .filter((x) => x.delta !== 0)
    .map((x) => ({ member_id: x.member_id, delta: { amount: x.delta, currency: book.settle_currency } }))
}

function sortEntries(a: CompareEntryView, b: CompareEntryView, from: Side, to: Side): number {
  const order: CompareEntity[] = ['day', 'item', 'leg', 'booking', 'expense', 'page']
  if (a.entity !== b.entity) return order.indexOf(a.entity) - order.indexOf(b.entity)
  const sortOf = (e: CompareEntryView) => {
    const all = [...to.content.items, ...from.content.items]
    return all.find((i) => i.id === e.entity_id)?.sort ?? e.title ?? ''
  }
  return sortOf(a).localeCompare(sortOf(b))
}

export interface CompareOptions {
  viewer: string
  viaAiOnly?: boolean
}

/** The comparison of two sides of one book, without the `from` / `to` ids. */
export function compareStates(
  d: MockDb,
  bookId: string,
  from: Side,
  to: Side,
  { viewer, viaAiOnly = false }: CompareOptions,
): Omit<CompareResult, 'from' | 'to'> {
  const who = attribution(d, bookId, from, to)
  const all: CompareEntryView[] = CONTENT_KEYS.flatMap((key) =>
    entriesOf(key, from, to, viewer).map((e) => {
      const cs = who.get(`${key}:${e.entity_id ?? `${bookId}:${e.date}`}`)
      return { ...e, change_set_id: cs?.id ?? null, actor: cs ? (clone(cs.actor) as Actor) : null }
    }),
  )
  const count = (entity: CompareEntity) => all.filter((e) => e.entity === entity).length
  const shown = viaAiOnly ? all.filter((e) => e.actor?.via === 'mcp') : all
  const keys = [...new Set(shown.map(sectionKey))].sort((a, b) => sectionRank(a).localeCompare(sectionRank(b)))
  const sections: CompareSectionView[] = keys.map((key) => {
    const kind = SECTION_ORDER.includes(key) ? (key as CompareSectionView['kind']) : 'day'
    return {
      key,
      kind,
      entries: shown.filter((e) => sectionKey(e) === key).sort((a, b) => sortEntries(a, b, from, to)),
      balance_effects: kind === 'ledger' ? balanceEffects(d, bookId, from, to, viewer) : null,
    }
  })
  const setIds = new Set(shown.map((e) => e.change_set_id).filter((x): x is string => Boolean(x)))
  const change_sets: CompareChangeSet[] = d.changeSets
    .filter((c) => setIds.has(c.id))
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .map((c) => ({ id: c.id, actor: clone(c.actor), summary: c.summary, created_at: c.created_at }))
  return {
    summary: {
      total: all.length,
      via_ai: all.filter((e) => e.actor?.via === 'mcp').length,
      by_category: {
        items: count('item'),
        legs: count('leg'),
        days: count('day'),
        bookings: count('booking'),
        ledger: count('expense'),
        pages: count('page'),
      },
    },
    sections,
    change_sets,
  }
}

/** A snapshot of the book against now. */
export function compareWithNow(d: MockDb, bookId: string, snapshotId: string, options: CompareOptions) {
  const snap = d.snapshots.find((s) => s.id === snapshotId)
  const content = d.snapshotContents.get(snapshotId)
  if (!snap || !content) return null
  return compareStates(
    d,
    bookId,
    { content, at: snap.created_at },
    { content: captureState(d, bookId), at: null },
    options,
  )
}
