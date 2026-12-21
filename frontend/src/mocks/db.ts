/**
 * In-memory backend state for MSW. Mirrors the rules in architecture.md §4
 * closely enough for pages to be built against: versions, change sets with
 * real revert, soft delete into a trash, server-computed fields.
 */
import type {
  Actor,
  Attachment,
  Book,
  BookListEntry,
  BookOverview,
  Booking,
  ChangeAction,
  DayCheck,
  DaySummary,
  Expense,
  Item,
  Journal,
  Leg,
  Me,
  Member,
  Page,
} from '@/api/types'
import type { AiConnection } from '@/api/ai.types'
import { phaseOn } from '@/lib/phase'
import { dateRange, todayIn } from '@/lib/time'
import { buildSampleAttachments, type StoredFile } from './fixtures/sampleAttachments'
import { buildSampleJournals, buildSamplePages, buildSampleShare, type StoredShare } from './fixtures/sampleBook'
import { compareWithNow, materializeSnapshots, type SnapshotContent } from './compare'
import { CHANGE_OP_SEEDS, type StoredChangeSet } from './fixtures/sampleChanges'
import { buildSampleLedger, type StoredRate, type StoredTransfer } from './fixtures/sampleLedger'
import {
  HISTORY_OP_SEEDS,
  historyChangeSets,
  sampleAiConnections,
  sampleSnapshots,
  type StoredSnapshot,
} from './fixtures/sampleHistory'
import { buildSampleTrip, SAMPLE, TIMEZONE } from './fixtures/sampleTrip'
import { buildSampleAlbum, type AlbumFiles, type StoredAlbumPhoto } from './fixtures/sampleAlbum'
import { newId, resetIds } from './ids'

export type Collection =
  | 'items'
  | 'legs'
  | 'bookings'
  | 'members'
  | 'books'
  | 'expenses'
  | 'transfers'
  | 'rates'
  | 'days'
  /** Milestone 4 */
  | 'attachments'
  /** Milestone 5 */
  | 'pages'
  | 'journals'
export type Entity =
  Item | Leg | Booking | Member | Book | Expense | StoredTransfer | StoredRate | DayRecord | Attachment | Page | Journal

/**
 * A day's own fields as a change-set operation sees them. Days have no id in
 * the contract (a day op has `entity_id: null` and a `date`); in the mock its
 * key is `book_id:date`, and it lives in `dayMeta`.
 */
export interface DayRecord {
  id: string
  book_id: string
  version: number
  created_at: string
  updated_at: string
  updated_by_member_id: string
  date: string
  city: string | null
  title: string | null
  photo_id: string | null
}

/**
 * One operation of a change set, as written: what it did and both sides.
 * `before` null = it created the entity; `after` null = it deleted it.
 */
export interface OpRecord {
  collection: Collection
  id: string
  action: ChangeAction
  before: Entity | null
  after: Entity | null
}

interface DayMeta {
  city: string | null
  title: string | null
  drift: number
  photo_id: string | null
  /** 0 until the day is first edited (data-model.md Day.version). */
  version: number
  updated_by_member_id: string | null
}

export interface TrashRecord {
  /** This deletion (TrashEntry.id); the entity's own id is `value.id`. */
  id: string
  entity: Collection
  value: Entity
  deleted_at: string
  deleted_by_member_id: string | null
}

export interface MockDb {
  loggedIn: boolean
  user: Me
  books: Book[]
  members: Member[]
  items: Item[]
  legs: Leg[]
  bookings: Booking[]
  /** Milestone 2: the ledger. `effective` and tax-refund `hints` are computed on read (mocks/ledger). */
  expenses: Expense[]
  transfers: StoredTransfer[]
  rates: StoredRate[]
  dayMeta: Map<string, DayMeta>
  checks: Record<string, DayCheck[]>
  changeSets: StoredChangeSet[]
  /** Change set id → its operations, for applied (and later reverted) sets. */
  ops: Map<string, OpRecord[]>
  /** Change set id → what a held set would do once confirmed. */
  held: Map<string, OpRecord[]>
  /** Change set id → indexes of its operations already reverted. */
  revertedOps: Map<string, Set<number>>
  /** Milestone 3: `diff_to_now` is computed on read; content lives in `snapshotContents`. */
  snapshots: StoredSnapshot[]
  trash: TrashRecord[]
  invite: Map<string, { enabled: boolean; token: string }>
  /** Milestone 4: attachments (privacy and `visibility` are applied on read, mocks/attachments.ts). */
  attachments: Attachment[]
  /** Attachment id → its bytes. Uploads are kept in memory. */
  files: Map<string, StoredFile>
  /** Booking ids whose next claim races with another member (once). */
  raceOnce: Set<string>
  /** Milestone 5: free pages, journal entries, and each book's read-only link settings. */
  pages: Page[]
  journals: Journal[]
  shares: Map<string, StoredShare>
  /** Milestone 3: snapshot id → the book as it was then (mocks/compare.ts). */
  snapshotContents: Map<string, SnapshotContent>
  /** Milestone 3: the logged-in user's AI connections. */
  aiConnections: AiConnection[]
  /**
   * 0.7.0, not in any answer: who marked each transfer and whether that mark
   * confirmed it at once (the backend's `TransferMark`). Only that marker may
   * take back a one-step confirmation.
   */
  transferMarks: Map<string, { marker: string; oneStep: boolean }>
  /** 0.7.0: book id → the member whose leaving deleted it (the last claimed one); only they restore it. */
  lastDeparture: Map<string, string>
  /** Milestone 8: 图册 (handlers/album.ts). Outside change sets, like the backend. */
  albumPhotos: StoredAlbumPhoto[]
  albumFiles: Map<string, AlbumFiles>
  /** Download tickets (`selection`): book, owner, photo ids, when they expire, whether used. */
  albumTickets: Map<string, { bookId: string; member: string; ids: string[]; expires: number; used: boolean }>
}

export const dayKey = (bookId: string, date: string) => `${bookId}:${date}`

/** Every day of every book as a DayRecord (a fresh array: write days with `put`). */
function dayRecords(state: MockDb): DayRecord[] {
  return [...state.dayMeta.entries()].map(([key, meta]) => {
    const date = key.slice(key.lastIndexOf(':') + 1)
    const bookId = key.slice(0, key.lastIndexOf(':'))
    return {
      id: key,
      book_id: bookId,
      version: meta.version,
      created_at: '',
      updated_at: '',
      updated_by_member_id: meta.updated_by_member_id ?? '',
      date,
      city: meta.city,
      title: meta.title,
      photo_id: meta.photo_id,
    }
  })
}

function find(db: MockDb, name: Collection, id: string): Entity | null {
  const list = name === 'days' ? dayRecords(db) : (db[name] as Entity[])
  return list.find((e) => e.id === id) ?? null
}

/**
 * The fixture's change history (sampleChanges.ts), as operations. Applied
 * seeds give the entity's earlier state; its later state is the next applied
 * seed's earlier state, or the entity as seeded now. Held seeds give what the
 * set would make of it.
 */
function installHistory(db: MockDb): void {
  const when = (csId: string) => db.changeSets.find((c) => c.id === csId)?.created_at ?? ''
  const seeds = [...CHANGE_OP_SEEDS, ...HISTORY_OP_SEEDS].sort((a, b) =>
    when(a.changeSetId).localeCompare(when(b.changeSetId)),
  )
  seeds.forEach((seed, i) => {
    const current = find(db, seed.collection, seed.id)
    if (!current) return
    const patched = (patch: Record<string, unknown> | null | undefined) =>
      patch === null || patch === undefined ? null : ({ ...current, ...patch } as Entity)
    const target = seed.after !== undefined ? db.held : db.ops
    let before: Entity | null = current
    let after: Entity | null = patched(seed.after)
    if (seed.after === undefined) {
      const next = seeds
        .slice(i + 1)
        .find((s) => s.after === undefined && s.collection === seed.collection && s.id === seed.id)
      before = patched(seed.before)
      after = next ? patched(next.before) : current
    }
    const action: ChangeAction = !before ? 'create' : !after ? 'delete' : 'update'
    const record: OpRecord = { collection: seed.collection, id: seed.id, action, before, after }
    target.set(seed.changeSetId, [...(target.get(seed.changeSetId) ?? []), record])
  })
}

function seed(now: Date): MockDb {
  const today = todayIn(TIMEZONE, now)
  const trip = buildSampleTrip(today, now)
  const ledger = buildSampleLedger(SAMPLE.bookId, trip.startDate, now)
  for (const e of ledger.expenses) {
    const booking = e.booking_id ? trip.bookings.find((b) => b.id === e.booking_id) : undefined
    if (booking) booking.expense_id = e.id
  }
  const created = trip.members[0]?.created_at ?? now.toISOString()
  const attachments = buildSampleAttachments(trip.startDate, now)
  const book: Book = {
    id: SAMPLE.bookId,
    book_id: SAMPLE.bookId,
    version: 3,
    created_at: created,
    updated_at: created,
    updated_by_member_id: SAMPLE.members.me,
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
  for (const d of trip.days) {
    dayMeta.set(dayKey(book.id, d.date), {
      city: d.city,
      title: d.title,
      drift: d.drift,
      photo_id: null,
      version: 0,
      updated_by_member_id: null,
    })
  }
  const db: MockDb = {
    loggedIn: true,
    user: { id: SAMPLE.userId, display_name: '阿树', avatar_url: null, csrf_token: SAMPLE.csrfToken },
    books: [book],
    members: trip.members,
    items: trip.items,
    legs: trip.legs,
    bookings: trip.bookings,
    expenses: ledger.expenses,
    transfers: ledger.transfers,
    rates: ledger.rates,
    dayMeta,
    checks: trip.checks,
    changeSets: [...trip.changeSets, ...historyChangeSets(book.id, now)],
    ops: new Map(),
    held: new Map(),
    revertedOps: new Map(),
    snapshots: sampleSnapshots(book.id, now, SAMPLE.members),
    trash: [],
    invite: new Map([[book.id, { enabled: true, token: SAMPLE.inviteToken }]]),
    attachments: attachments.attachments,
    files: attachments.files,
    raceOnce: new Set([SAMPLE.raceBookingId]),
    pages: buildSamplePages(trip.startDate, now),
    journals: buildSampleJournals(trip.startDate, now),
    shares: new Map([[book.id, buildSampleShare(now)]]),
    snapshotContents: new Map(),
    aiConnections: sampleAiConnections(book.id, now),
    transferMarks: new Map(),
    lastDeparture: new Map(),
    albumPhotos: buildSampleAlbum(trip.startDate, now),
    albumFiles: new Map(),
    albumTickets: new Map(),
  }
  installHistory(db)
  syncAttachmentIds(db)
  materializeSnapshots(db)
  return db
}

export let db: MockDb = seed(new Date())

/** Fresh state. Tests call this in `beforeEach` (see src/test/setup.ts). */
export function resetDb(now: Date = new Date()): void {
  resetIds()
  db = seed(now)
}

// --- computed fields ---------------------------------------------------------

function phaseOf(book: Book): Book['phase'] {
  return phaseOn(book, todayIn(book.timezone))
}

function baselineOf(book: Book): Book['baseline'] {
  const final = db.snapshots.find((s) => s.book_id === book.id && s.is_current_final)
  if (!final) return null
  const diff = compareWithNow(db, book.id, final.id, { viewer: book.me })
  const since = db.changeSets.filter(
    (c) => c.book_id === book.id && c.created_at > final.created_at && c.status === 'applied',
  )
  const highlights = [...since]
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .slice(0, 3)
    .map((c) => ({ change_set_id: c.id, actor: c.actor, summary: c.summary, op_count: c.op_count }))
  return {
    snapshot_id: final.id,
    set_at: final.created_at,
    set_by_member_id: final.created_by_member_id,
    changes_since: diff?.summary.total ?? 0,
    ai_changes_since: diff?.summary.via_ai ?? 0,
    highlights,
  }
}

export function viewBook(book: Book): Book {
  const me = db.members.find((m) => m.book_id === book.id && m.claimed && m.id === book.me)
  return {
    ...book,
    ...photoFields(photoIdsOn(db, book.id, 'book', book.id), book.cover_photo_id, 'cover_photo_id'),
    phase: phaseOf(book),
    baseline: baselineOf(book),
    me: me?.id ?? book.me,
  }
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
    version: meta?.version ?? 0,
    updated_by_member_id: meta?.updated_by_member_id ?? null,
    city: meta?.city ?? null,
    title: meta?.title ?? null,
    stay_item_id: stay?.id ?? null,
    stay_title: stay?.place?.name ?? stay?.title ?? null,
    item_count: db.items.filter((i) => i.book_id === bookId && i.date === date).length,
    drift: dayDrift(bookId, date),
    ...photoFields(photoIdsOn(db, bookId, 'day', date), meta?.photo_id ?? null, 'photo_id'),
  }
}

/** How many differences this day has from the current 定稿 (computed, data-model.md Day.drift). */
function dayDrift(bookId: string, date: string): number {
  const book = findBook(bookId)
  const final = db.snapshots.find((s) => s.book_id === bookId && s.is_current_final)
  if (!book || !final) return 0
  const diff = compareWithNow(db, bookId, final.id, { viewer: book.me })
  return diff?.sections.find((s) => s.key === date)?.entries.length ?? 0
}

export function overview(book: Book): BookOverview {
  const bookings = db.bookings.filter((b) => b.book_id === book.id && b.status !== 'dropped')
  return {
    book: viewBook(book),
    // Like the backend: the overview lists active members only; GET /members has everyone.
    members: bookMembers(book.id).filter((m) => m.status === 'active'),
    days: dateRange(book.start_date, book.end_date).map((d) => daySummary(book.id, d)),
    counts: {
      inbox: db.attachments.filter(
        (a) => a.book_id === book.id && a.role === 'inbox' && a.uploaded_by_member_id === book.me,
      ).length,
      bookings_todo: bookings.filter((b) => b.status === 'todo').length,
      bookings_total: bookings.length,
    },
  }
}

// --- writes ------------------------------------------------------------------

export function collection<T extends Entity>(name: Collection): T[] {
  return (name === 'days' ? dayRecords(db) : db[name]) as T[]
}

/** The day as a DayRecord, for a change-set operation. */
export function dayRecord(bookId: string, date: string): DayRecord {
  const key = dayKey(bookId, date)
  if (!db.dayMeta.has(key)) {
    db.dayMeta.set(key, { city: null, title: null, drift: 0, photo_id: null, version: 0, updated_by_member_id: null })
  }
  return find(db, 'days', key) as DayRecord
}

/** Put `next` in place of entity `id` (null removes it). */
export function put(name: Collection, id: string, next: Entity | null): void {
  if (name === 'days') {
    const old = db.dayMeta.get(id)
    const day = next as DayRecord | null
    if (old && day) {
      const { city, title, photo_id, version, updated_by_member_id } = day
      db.dayMeta.set(id, { ...old, city, title, photo_id, version, updated_by_member_id })
    }
    return
  }
  const list = collection<Entity>(name)
  const i = list.findIndex((e) => e.id === id)
  if (next === null) {
    if (i >= 0) list.splice(i, 1)
  } else if (i >= 0) list[i] = next
  else list.push(next)
}

export interface CommitOptions {
  /** The AI's own sentence. Web saves and reverts have none (data-model.md ChangeSet.summary). */
  summary?: string | null
  /** The `X-Change-Set` request header: join that set of the same book. */
  join?: string | null
  /** Who did it; defaults to the viewer's member in the book. */
  actor?: Actor
}

function webActor(bookId: string): Actor {
  return {
    member_id: findBook(bookId)?.me ?? SAMPLE.members.me,
    via: 'web',
    ai_connection_id: null,
    client_name: null,
  }
}

/** Apply writes as one change set (or join an existing one) and return its id. */
export function commit(bookId: string, ops: OpRecord[], options: CommitOptions = {}): string {
  for (const op of ops) put(op.collection, op.id, op.after)
  syncAttachmentIds(db)
  const { join = null, summary = null, actor = webActor(bookId) } = options
  const existing = join ? db.changeSets.find((c) => c.id === join && c.book_id === bookId) : undefined
  if (existing) {
    existing.op_count += ops.length
    db.ops.set(existing.id, [...(db.ops.get(existing.id) ?? []), ...ops])
    return existing.id
  }
  const id = newId()
  db.changeSets.unshift({
    id,
    book_id: bookId,
    created_at: new Date().toISOString(),
    actor,
    summary,
    status: 'applied',
    op_count: ops.length,
    pre_snapshot_id: null,
  })
  db.ops.set(id, ops)
  return id
}

/** A new version of `entity` with `patch`, written by `by`. */
export function bumped<T extends Entity>(entity: T, patch: Partial<T>, by: string): T {
  return {
    ...entity,
    ...patch,
    version: entity.version + 1,
    updated_at: new Date().toISOString(),
    updated_by_member_id: by,
  }
}

/** Soft delete: keep the entity for 30 days with who deleted it. */
export function moveToTrash(name: Collection, value: Entity, by: string | null): void {
  db.trash.push({ id: newId(), entity: name, value, deleted_at: new Date().toISOString(), deleted_by_member_id: by })
}

export function takeFromTrash(name: Collection, id: string): void {
  db.trash = db.trash.filter((t) => !(t.entity === name && t.value.id === id))
}

// --- milestone 4: attachments on other entities ----------------------------------

/** The 配图 on a book cover, a day or an item, oldest first (openapi PhotoIDs). */
function photoIdsOn(state: MockDb, bookId: string, type: 'book' | 'day' | 'item' | 'candidate', id: string): string[] {
  return state.attachments
    .filter((a) => a.book_id === bookId && a.role === 'photo' && a.target?.type === type && a.target.id === id)
    .sort((a, b) => a.created_at.localeCompare(b.created_at) || a.id.localeCompare(b.id))
    .map((a) => a.id)
}

/**
 * openapi PhotoIDs: `photo_ids` only when there are pictures; the main one is
 * the chosen one while it is still there, else the earliest.
 */
function photoFields<K extends 'photo_id' | 'cover_photo_id'>(ids: string[], chosen: string | null, key: K) {
  const main = chosen && ids.includes(chosen) ? chosen : (ids[0] ?? null)
  return { [key]: main, ...(ids.length ? { photo_ids: ids } : {}) } as Record<K, string | null> & {
    photo_ids?: string[]
  }
}

/**
 * Keep the computed `attachment_ids` of items and expenses in step with the
 * attachments filed on them. Replaces the entity object only when it changes,
 * so change-set records keep their own copies.
 */
function syncAttachmentIds(state: MockDb): void {
  const on = (type: 'item' | 'expense' | 'booking', id: string) =>
    state.attachments
      .filter((a) => a.target?.type === type && a.target.id === id && a.role !== 'photo')
      .sort((a, b) => a.created_at.localeCompare(b.created_at) || a.id.localeCompare(b.id))
      .map((a) => a.id)
  const same = (a: string[] | undefined, b: string[] | undefined) =>
    (a ?? []).length === (b ?? []).length && (a ?? []).every((x, i) => x === b?.[i])
  state.items.forEach((it, i) => {
    const ids = on('item', it.id)
    // Each candidate's own pictures; a chosen one's pictures become the item's too (openapi chooseCandidate).
    const candidates = it.candidates?.map((c) => ({
      ...c,
      photo_ids: photoIdsOn(state, it.book_id, 'candidate', c.id),
    }))
    const chosen = candidates?.find((c) => c.id === it.chosen_candidate_id)?.photo_ids ?? []
    const all = [...photoIdsOn(state, it.book_id, 'item', it.id), ...chosen]
    const photos = photoFields(all, it.cover_photo_id, 'cover_photo_id')
    const sameCandidates = (it.candidates ?? []).every((c, k) => same(c.photo_ids, candidates?.[k]?.photo_ids))
    if (
      same(ids, it.attachment_ids) &&
      same(photos.photo_ids, it.photo_ids) &&
      photos.cover_photo_id === it.cover_photo_id &&
      sameCandidates
    )
      return
    const { photo_ids: _old, ...rest } = it
    void _old
    state.items[i] = { ...rest, attachment_ids: ids, ...photos, ...(candidates ? { candidates } : {}) }
  })
  // openapi Booking: attachment_ids is left out when there is none.
  state.bookings.forEach((b, i) => {
    const ids = on('booking', b.id)
    if (same(ids, b.attachment_ids) && ids.length > 0 === 'attachment_ids' in b) return
    const { attachment_ids: _old, ...rest } = b
    void _old
    state.bookings[i] = ids.length ? { ...rest, attachment_ids: ids } : rest
  })
  state.expenses.forEach((e, i) => {
    const ids = on('expense', e.id)
    if (!same(ids, e.attachment_ids)) state.expenses[i] = { ...e, attachment_ids: ids }
  })
}
