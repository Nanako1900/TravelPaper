/**
 * Snapshots and comparisons for the mock backend (architecture.md §4.5), as
 * pure functions over a MockDb passed in — db.ts calls them while seeding.
 *
 *  - A snapshot's content is the book's items, legs, bookings, expenses,
 *    days' own fields (city, title, 配图) and pages at that moment. Snapshots made at runtime copy the current state; the
 *    fixture's are rebuilt by undoing, newest first, every change set made
 *    after them (`stateAt`).
 *  - A comparison matches the two sides by entity id, as the server does
 *    (openapi Compare): only in the newer side is `add`, only in the older
 *    is `remove`, in both but different is `modify` (a move is a modify of
 *    `date` or `sort`). Each difference names the latest change set that
 *    touched that thing, carries the thing's current `version` (0 when it is
 *    gone now), and a day is addressed by `date` with `entity_id` null.
 */
import type { CompareChangeSet, CompareEntity, CompareEntry, CompareResult, CompareSection } from '@/api/history.types'
import type { Actor, Booking, Expense, FieldChange, Item, Leg, Member, Page } from '@/api/types'
import { convertedTotal, memberBalances, rateMap } from '@/features/ledger/engine'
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

/** Add and remove list every visible field of the whole thing (openapi CompareEntry). */
function allFields(e: Entity, side: 'before' | 'after'): FieldChange[] {
  const r = e as unknown as Record<string, unknown>
  return Object.keys(r)
    .filter((k) => !SKIP.has(k) && k !== 'date' && r[k] !== null && r[k] !== undefined)
    .map((name) => ({ name, before: side === 'before' ? r[name] : null, after: side === 'after' ? r[name] : null }))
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

/** A difference before attribution, with the section it goes in (the wire entry has no date except for a day). */
interface Raw {
  key: ContentKey
  /** The mock's own id (a day's is `book_id:date`). */
  id: string
  section: string
  /** For sorting within the section. */
  sort: string
  older: Entity | null
  newer: Entity | null
  entry: Omit<CompareEntry, 'change_set_id' | 'actor'>
}

function sectionOf(key: ContentKey, thing: Entity): string {
  if (key === 'bookings') return 'bookings'
  if (key === 'expenses') return 'ledger'
  if (key === 'pages') return 'pages'
  return (thing as Item | Leg | DayRecord).date
}

function rawEntries(key: ContentKey, from: Side, to: Side, now: SnapshotContent, viewer: string): Raw[] {
  const older = new Map((from.content[key] as Entity[]).filter((e) => visible(e, key, viewer)).map((e) => [e.id, e]))
  const newer = new Map((to.content[key] as Entity[]).filter((e) => visible(e, key, viewer)).map((e) => [e.id, e]))
  const current = new Map((now[key] as Entity[]).map((e) => [e.id, e]))
  const ids = [...new Set([...older.keys(), ...newer.keys()])]
  return ids.flatMap((id): Raw[] => {
    // A day is always there: a missing record is a day with empty fields.
    const blank = () => {
      const day = (older.get(id) ?? newer.get(id)) as DayRecord
      return blankDay(day.book_id, day.date)
    }
    const b = older.get(id) ?? (key === 'days' ? blank() : null)
    const a = newer.get(id) ?? (key === 'days' ? blank() : null)
    const fields = b && a ? fieldsBetween(b, a) : b ? allFields(b, 'before') : a ? allFields(a, 'after') : []
    if (b && a && fields.length === 0) return []
    const kind = !b ? 'add' : !a ? 'remove' : 'modify'
    const thing = (a ?? b) as Entity
    const day = key === 'days' ? (thing as DayRecord).date : null
    const entry = {
      entity: ENTITY[key],
      entity_id: day ? null : id,
      ...(day ? { date: day } : {}),
      kind,
      title: day ? null : titleOf(thing),
      fields: fields as CompareEntry['fields'],
      count: 1,
      version: current.get(id)?.version ?? 0,
    } as const
    const sort = key === 'items' ? (thing as Item).sort : (titleOf(thing) ?? '')
    return [{ key, id, section: sectionOf(key, thing), sort, older: b, newer: a, entry }]
  })
}

const SECTION_ORDER = ['bookings', 'ledger', 'pages']

function sectionRank(key: string): string {
  const i = SECTION_ORDER.indexOf(key)
  return i < 0 ? `0${key}` : `1${i}`
}

const ENTITY_ORDER: CompareEntity[] = ['day', 'item', 'leg', 'booking', 'expense', 'page']

function sortRaw(a: Raw, b: Raw): number {
  if (a.entry.entity !== b.entry.entity)
    return ENTITY_ORDER.indexOf(a.entry.entity) - ENTITY_ORDER.indexOf(b.entry.entity)
  return a.sort.localeCompare(b.sort)
}

/** One expense's own effect on each person's net, settle currency: its newer side minus its older side. */
function balanceEffects(d: MockDb, bookId: string, raw: Raw, viewer: string) {
  const book = d.books.find((b) => b.id === bookId)
  if (!book) return []
  const members: Member[] = d.members.filter((m) => m.book_id === bookId)
  const common = {
    members,
    settle: book.settle_currency,
    rates: rateMap(d.rates.filter((r) => r.book_id === bookId)),
    transfers: [],
  }
  const shared = (e: Entity | null) => {
    const x = e as Expense | null
    return x && x.split.mode !== 'personal' && visible(x, 'expenses', viewer) ? [x] : []
  }
  const before = memberBalances({ ...common, expenses: shared(raw.older) })
  const after = memberBalances({ ...common, expenses: shared(raw.newer) })
  return after
    .map((a) => ({
      member_id: a.member_id,
      delta: a.net - (before.find((b) => b.member_id === a.member_id)?.net ?? 0),
    }))
    .filter((x) => x.delta !== 0)
    .map((x) => ({ member_id: x.member_id, delta: { amount: x.delta, currency: book.settle_currency } }))
}

/** What the visible shared expenses of one side cost, settle currency (CompareSummary.budget, without estimates). */
function budgetOf(d: MockDb, bookId: string, content: SnapshotContent, viewer: string) {
  const book = d.books.find((b) => b.id === bookId)
  const settle = book?.settle_currency ?? 'CNY'
  const rates = rateMap(d.rates.filter((r) => r.book_id === bookId))
  const amount = content.expenses
    .filter((e) => e.split.mode !== 'personal' && visible(e, 'expenses', viewer))
    .reduce((sum, e) => sum + (convertedTotal(e, settle, rates)?.amount ?? 0), 0)
  return { estimate: null, actual: { amount, currency: settle } }
}

const CATEGORY: Record<ContentKey, keyof CompareResult['summary']['by_category']> = {
  items: 'items',
  days: 'items',
  legs: 'legs',
  bookings: 'bookings',
  expenses: 'ledger',
  pages: 'pages',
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
  const now = captureState(d, bookId)
  const all = CONTENT_KEYS.flatMap((key) => rawEntries(key, from, to, now, viewer)).map((raw) => {
    const cs = who.get(`${raw.key}:${raw.id}`)
    const entry: CompareEntry = {
      ...raw.entry,
      change_set_id: cs?.id ?? null,
      actor: cs ? (clone(cs.actor) as Actor) : null,
      ...(raw.key === 'expenses' ? { balance_effects: balanceEffects(d, bookId, raw, viewer) } : {}),
    }
    return { raw, entry }
  })
  const shown = viaAiOnly ? all.filter((x) => x.entry.actor?.via === 'mcp') : all
  const keys = [...new Set(shown.map((x) => x.raw.section))].sort((a, b) =>
    sectionRank(a).localeCompare(sectionRank(b)),
  )
  const sections: CompareSection[] = keys.map((key) => ({
    key,
    label: key,
    entries: shown
      .filter((x) => x.raw.section === key)
      .sort((a, b) => sortRaw(a.raw, b.raw))
      .map((x) => x.entry),
  }))
  const byCategory = { items: 0, legs: 0, bookings: 0, ledger: 0, attachments: 0, pages: 0 }
  for (const x of all) byCategory[CATEGORY[x.raw.key]]++
  const kindCount = (k: CompareEntry['kind']) => all.filter((x) => x.entry.kind === k).length
  return {
    summary: {
      total: all.length,
      via_ai: all.filter((x) => x.entry.actor?.via === 'mcp').length,
      by_category: byCategory,
      by_kind: { add: kindCount('add'), remove: kindCount('remove'), modify: kindCount('modify') },
      budget: { before: budgetOf(d, bookId, from.content, viewer), after: budgetOf(d, bookId, to.content, viewer) },
    },
    sections,
    change_sets: referencedSets(
      d,
      shown.map((x) => x.entry),
    ),
  }
}

/**
 * openapi Compare.change_sets: the change sets the returned entries point at,
 * first referenced first, each once. `summary` only for an AI's set (a web
 * save has none), like the activity feed's detail.
 */
function referencedSets(d: MockDb, entries: CompareEntry[]): CompareChangeSet[] {
  const out: CompareChangeSet[] = []
  const seen = new Set<string>()
  for (const e of entries) {
    if (!e.change_set_id || seen.has(e.change_set_id)) continue
    seen.add(e.change_set_id)
    const cs = d.changeSets.find((c) => c.id === e.change_set_id)
    if (!cs) continue
    const viaAi = cs.actor.via === 'mcp'
    out.push({
      id: cs.id,
      actor: clone(cs.actor) as Actor,
      via_ai: viaAi,
      summary: viaAi ? cs.summary : null,
      created_at: cs.created_at,
    })
  }
  return out
}

/**
 * A 定稿 copy (set-final) holds its source's content; changes are attributed
 * from the source's time, not from when the copy was made. Snapshot id → that time.
 */
export const snapshotAsOf = new Map<string, string>()

/** The time a snapshot's content stands for. */
export const asOf = (s: { id: string; created_at: string }): string => snapshotAsOf.get(s.id) ?? s.created_at

/** A snapshot of the book against now. */
export function compareWithNow(d: MockDb, bookId: string, snapshotId: string, options: CompareOptions) {
  const snap = d.snapshots.find((s) => s.id === snapshotId)
  const content = d.snapshotContents.get(snapshotId)
  if (!snap || !content) return null
  return compareStates(d, bookId, { content, at: asOf(snap) }, { content: captureState(d, bookId), at: null }, options)
}
