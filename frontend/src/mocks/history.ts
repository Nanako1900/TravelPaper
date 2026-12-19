/**
 * The mock backend's history (architecture.md §4.5): snapshots as the API
 * shows them, comparisons, and restores. A restore is a new change set, so it
 * can be undone with the ordinary revert; a whole-version restore saves a
 * snapshot first.
 */
import type {
  CompareEntryView,
  CompareResult,
  RestoreOutcome,
  RestoreResult,
  RestoreScope,
  SnapshotEntry,
} from '@/api/history.types'
import type { Book, SnapshotKind } from '@/api/types'
import { captureState, compareStates, compareWithNow, type ContentKey } from './compare'
import {
  collection,
  commit,
  db,
  dayRecord,
  moveToTrash,
  takeFromTrash,
  type DayRecord,
  type Entity,
  type OpRecord,
} from './db'
import type { StoredSnapshot } from './fixtures/sampleHistory'
import { newId } from './ids'
import { isSettled } from './ledger'

const KEY_OF: Record<CompareEntryView['entity'], ContentKey | null> = {
  item: 'items',
  leg: 'legs',
  booking: 'bookings',
  expense: 'expenses',
  day: 'days',
  page: 'pages',
}

export const SCOPE_KEYS: Record<RestoreScope, ContentKey[]> = {
  itinerary: ['items', 'legs', 'days'],
  bookings: ['bookings'],
  ledger: ['expenses'],
  pages: ['pages'],
}

export function bookSnapshots(bookId: string): StoredSnapshot[] {
  return db.snapshots.filter((s) => s.book_id === bookId).sort((a, b) => b.created_at.localeCompare(a.created_at))
}

export function viewSnapshot(s: StoredSnapshot, book: Book): SnapshotEntry {
  return { ...s, diff_to_now: compareWithNow(db, book.id, s.id, { viewer: book.me })?.summary.total ?? 0 }
}

/** The default `from`: the current 定稿, else the earliest version (product design §10.3). */
export function defaultFrom(bookId: string): StoredSnapshot | undefined {
  const all = bookSnapshots(bookId)
  return all.find((s) => s.is_current_final) ?? all[all.length - 1]
}

export function findSnapshot(bookId: string, id: string): StoredSnapshot | undefined {
  return db.snapshots.find((s) => s.book_id === bookId && s.id === id)
}

export function compareResult(
  book: Book,
  from: StoredSnapshot,
  to: StoredSnapshot | null,
  viaAiOnly: boolean,
): CompareResult {
  const side = (s: StoredSnapshot | null) =>
    s
      ? { content: db.snapshotContents.get(s.id) ?? captureState(db, book.id), at: s.created_at }
      : { content: captureState(db, book.id), at: null }
  const body = compareStates(db, book.id, side(from), side(to), { viewer: book.me, viaAiOnly })
  return { from: from.id, to: to ? to.id : 'now', ...body }
}

interface NewSnapshot {
  kind: SnapshotKind
  name: string | null
  by: string | null
  changeSetId?: string | null
  final?: boolean
}

export function createSnapshot(
  book: Book,
  { kind, name, by, changeSetId = null, final = false }: NewSnapshot,
): StoredSnapshot {
  const now = new Date().toISOString()
  const snap: StoredSnapshot = {
    id: newId(),
    book_id: book.id,
    created_at: now,
    kind,
    name,
    created_by_member_id: by,
    change_set_id: changeSetId,
    is_current_final: false,
    final_set_at: null,
    final_set_by_member_id: null,
  }
  db.snapshots.push(snap)
  db.snapshotContents.set(snap.id, captureState(db, book.id))
  if (final) setFinal(book.id, snap, by)
  return snap
}

export function setFinal(bookId: string, snap: StoredSnapshot, by: string | null): void {
  for (const s of db.snapshots) if (s.book_id === bookId) s.is_current_final = false
  snap.is_current_final = true
  snap.final_set_at = new Date().toISOString()
  snap.final_set_by_member_id = by
}

/** The write that puts one thing back the way `from` had it. */
function restoreWrite(entry: CompareEntryView, from: StoredSnapshot, by: string): OpRecord | null {
  const key = KEY_OF[entry.entity]
  if (key === 'days' && entry.date) return restoreDay(entry.date, from, by)
  if (!key || !entry.entity_id) return null
  const id = entry.entity_id
  const target = (db.snapshotContents.get(from.id)?.[key] as Entity[] | undefined)?.find((e) => e.id === id) ?? null
  const current = collection<Entity>(key).find((e) => e.id === id) ?? null
  const now = new Date().toISOString()
  if (!target && current) {
    moveToTrash(key, current, by)
    return { collection: key, id, action: 'delete', before: current, after: null }
  }
  if (!target) return null
  if (!current) takeFromTrash(key, id)
  const version = (current?.version ?? target.version) + 1
  const after = { ...JSON.parse(JSON.stringify(target)), version, updated_at: now, updated_by_member_id: by } as Entity
  return { collection: key, id, action: current ? 'update' : 'create', before: current, after }
}

/** A day's own fields back as `from` had them (no record then: all empty). */
function restoreDay(date: string, from: StoredSnapshot, by: string): OpRecord | null {
  const before = dayRecord(from.book_id, date)
  const then = db.snapshotContents.get(from.id)?.days.find((d) => d.date === date)
  const fields = { city: then?.city ?? null, title: then?.title ?? null, photo_id: then?.photo_id ?? null }
  if (fields.city === before.city && fields.title === before.title && fields.photo_id === before.photo_id) return null
  const after: DayRecord = {
    ...before,
    ...fields,
    version: before.version + 1,
    updated_at: new Date().toISOString(),
    updated_by_member_id: by,
  }
  return { collection: 'days', id: before.id, action: 'update', before, after }
}

const outcome = (e: CompareEntryView, reason: RestoreOutcome['reason']): RestoreOutcome => ({
  entry_id: e.id,
  title: e.title,
  entity: e.entity,
  outcome: reason ? 'skipped' : 'restored',
  reason,
})

interface Wanted {
  id: string
  /** The version the user saw now; null to skip the check (whole-version restore). */
  version: number | null
}

/** Put the wanted differences back as `from` had them, in one change set. */
export function restoreEntries(book: Book, from: StoredSnapshot, wanted: Wanted[], by: string) {
  const diff = compareResult(book, from, null, false)
  const entries = diff.sections.flatMap((s) => s.entries)
  const settled = isSettled(book)
  const ops: OpRecord[] = []
  const results: RestoreOutcome[] = wanted.map((w) => {
    const entry = entries.find((e) => e.id === w.id)
    if (!entry) return { entry_id: w.id, title: null, entity: 'item', outcome: 'skipped', reason: 'unchanged' }
    if (w.version !== null && entry.now_version !== w.version) return outcome(entry, 'changed_since')
    if (entry.entity === 'expense' && settled) return outcome(entry, 'settled')
    const op = restoreWrite(entry, from, by)
    if (!op) return outcome(entry, 'unchanged')
    ops.push(op)
    return outcome(entry, null)
  })
  const changeSetId = ops.length > 0 ? commit(book.id, ops) : null
  return { changeSetId, results }
}

/** 整版恢复: save a snapshot of now, then restore every difference in the chosen scopes. */
export function restoreSnapshot(book: Book, from: StoredSnapshot, scopes: RestoreScope[], by: string) {
  const keys = new Set(scopes.flatMap((s) => SCOPE_KEYS[s]))
  const diff = compareResult(book, from, null, false)
  const wanted = diff.sections
    .flatMap((s) => s.entries)
    .filter((e) => {
      const key = KEY_OF[e.entity]
      return key !== null && keys.has(key)
    })
    .map((e) => ({ id: e.id, version: null }))
  const pre = createSnapshot(book, { kind: 'auto_restore', name: null, by })
  const { changeSetId, results } = restoreEntries(book, from, wanted, by)
  const cs = changeSetId ? db.changeSets.find((c) => c.id === changeSetId) : undefined
  if (cs) cs.pre_snapshot_id = pre.id
  return { changeSetId, results, preSnapshotId: pre.id }
}

export type { RestoreResult }
