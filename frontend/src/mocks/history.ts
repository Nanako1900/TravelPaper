/**
 * The mock backend's history (architecture.md §4.5), shaped like the server
 * (openapi 快照与对比): snapshots as the API shows them, comparisons, and
 * restores. A restore is a new change set, so it can be undone with the
 * ordinary revert; a whole-version restore saves an `auto_restore` snapshot
 * first, tied to the restore's change set.
 */
import type {
  CompareEntry,
  CompareResult,
  RestoreCurrent,
  RestoreResult,
  RestoreScope,
  RestoreSkipped,
  SnapshotEntry,
} from '@/api/history.types'
import type { Book, SnapshotKind } from '@/api/types'
import { asOf, captureState, compareStates, compareWithNow, snapshotAsOf, type ContentKey } from './compare'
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

/** The entities this mock compares and restores. */
export type MockEntity = 'item' | 'leg' | 'booking' | 'expense' | 'day' | 'page'

export const KEY_OF: Record<MockEntity, ContentKey> = {
  item: 'items',
  leg: 'legs',
  booking: 'bookings',
  expense: 'expenses',
  day: 'days',
  page: 'pages',
}

export const isMockEntity = (e: unknown): e is MockEntity => typeof e === 'string' && e in KEY_OF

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
      ? { content: db.snapshotContents.get(s.id) ?? captureState(db, book.id), at: asOf(s) }
      : { content: captureState(db, book.id), at: null }
  const body = compareStates(db, book.id, side(from), side(to), { viewer: book.me, viaAiOnly })
  return { from: from.id, to: to ? to.id : 'now', ...body }
}

interface NewSnapshot {
  kind: SnapshotKind
  name: string | null
  by: string | null
  changeSetId?: string | null
}

export function createSnapshot(book: Book, { kind, name, by, changeSetId = null }: NewSnapshot): StoredSnapshot {
  const snap: StoredSnapshot = {
    id: newId(),
    book_id: book.id,
    created_at: new Date().toISOString(),
    kind,
    name,
    created_by_member_id: by,
    change_set_id: changeSetId,
    is_current_final: false,
  }
  db.snapshots.push(snap)
  db.snapshotContents.set(snap.id, captureState(db, book.id))
  return snap
}

/**
 * set-final: a new snapshot of kind `final` with the source's content (the
 * source and the old 定稿 stay). It carries `name`, or the source's.
 */
export function setFinal(book: Book, source: StoredSnapshot, name: string, by: string): StoredSnapshot {
  for (const s of db.snapshots) if (s.book_id === book.id) s.is_current_final = false
  const snap: StoredSnapshot = {
    id: newId(),
    book_id: book.id,
    created_at: new Date().toISOString(),
    kind: 'final',
    name,
    created_by_member_id: by,
    change_set_id: null,
    is_current_final: true,
  }
  db.snapshots.push(snap)
  const content = db.snapshotContents.get(source.id) ?? captureState(db, book.id)
  db.snapshotContents.set(snap.id, JSON.parse(JSON.stringify(content)) as typeof content)
  snapshotAsOf.set(snap.id, asOf(source))
  return snap
}

/** What a restore addresses: one thing by id, or a day by its date. */
export interface RestoreKey {
  entity: MockEntity
  /** The thing's id; for a day, its date. */
  id: string
}

const keyOfEntry = (e: CompareEntry): RestoreKey | null =>
  isMockEntity(e.entity) ? { entity: e.entity, id: e.entity === 'day' ? (e.date ?? '') : (e.entity_id ?? '') } : null

const skippedOf = (k: RestoreKey, reason: RestoreSkipped['reason']): RestoreSkipped =>
  k.entity === 'day'
    ? { entity: 'day', entity_id: null, date: k.id, reason }
    : { entity: k.entity, entity_id: k.id, date: null, reason }

/** The thing as it is now: its current version (0 when gone) and who last wrote it. */
function currentOf(book: Book, k: RestoreKey): { version: number; by: string | null; record: Entity | null } {
  if (k.entity === 'day') {
    const d = dayRecord(book.id, k.id)
    return { version: d.version, by: d.updated_by_member_id || null, record: d }
  }
  const record = collection<Entity>(KEY_OF[k.entity]).find((e) => e.id === k.id) ?? null
  return { version: record?.version ?? 0, by: record?.updated_by_member_id ?? null, record }
}

/** A single restore's 409 `details.current`. */
export function restoreCurrent(book: Book, k: RestoreKey): RestoreCurrent {
  const { version, by, record } = currentOf(book, k)
  const fields =
    version === 0 || !record
      ? []
      : Object.entries(record as unknown as Record<string, unknown>)
          .filter(([name]) => !['id', 'book_id', 'version', 'created_at', 'updated_at'].includes(name))
          .map(([name, after]) => ({ name, before: null, after }) as RestoreCurrent['fields'][number])
  const { entity, entity_id, date } = skippedOf(k, 'conflict')
  return { entity, entity_id, date, version, updated_by_member_id: by, fields }
}

export const currentVersion = (book: Book, k: RestoreKey): number => currentOf(book, k).version

/** The write that puts one thing back the way `from` had it; null when it already is. */
function restoreWrite(k: RestoreKey, from: StoredSnapshot, by: string): OpRecord | null {
  if (k.entity === 'day') return restoreDay(k.id, from, by)
  const key = KEY_OF[k.entity]
  const target = (db.snapshotContents.get(from.id)?.[key] as Entity[] | undefined)?.find((e) => e.id === k.id) ?? null
  const current = collection<Entity>(key).find((e) => e.id === k.id) ?? null
  if (!target && current) {
    moveToTrash(key, current, by)
    return { collection: key, id: k.id, action: 'delete', before: current, after: null }
  }
  if (!target) return null
  if (!current) takeFromTrash(key, k.id)
  const version = (current?.version ?? target.version) + 1
  const now = new Date().toISOString()
  const after = { ...JSON.parse(JSON.stringify(target)), version, updated_at: now, updated_by_member_id: by } as Entity
  return { collection: key, id: k.id, action: current ? 'update' : 'create', before: current, after }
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

/** Put these things back as `from` had them, in one change set. Settled shared expenses are skipped. */
function restoreKeys(book: Book, from: StoredSnapshot, wanted: RestoreKey[], by: string) {
  const settled = isSettled(book)
  const ops: OpRecord[] = []
  const skipped: RestoreSkipped[] = []
  for (const k of wanted) {
    if (k.entity === 'expense' && settled) {
      skipped.push(skippedOf(k, 'settled'))
      continue
    }
    const op = restoreWrite(k, from, by)
    if (op) ops.push(op)
  }
  const changeSetId = ops.length > 0 ? commit(book.id, ops) : null
  return { change_set_id: changeSetId, restored: ops.length, skipped } satisfies RestoreResult
}

/** One difference (the caller has checked If-Match against `currentVersion`). */
export function restoreOne(book: Book, from: StoredSnapshot, k: RestoreKey, by: string): RestoreResult {
  return restoreKeys(book, from, [k], by)
}

/**
 * Every change of one change set, back as it was before it (restore by
 * group): a thing changed again since is skipped as `conflict`.
 */
export function restoreGroup(book: Book, changeSetId: string, by: string): RestoreResult {
  const settled = isSettled(book)
  const ops: OpRecord[] = []
  const skipped: RestoreSkipped[] = []
  for (const op of db.ops.get(changeSetId) ?? []) {
    const entity = (Object.keys(KEY_OF) as MockEntity[]).find((e) => KEY_OF[e] === op.collection)
    if (!entity) continue
    // A day's mock id is `book_id:date`.
    const k: RestoreKey = { entity, id: entity === 'day' ? op.id.slice(book.id.length + 1) : op.id }
    if (entity === 'expense' && settled) {
      skipped.push(skippedOf(k, 'settled'))
      continue
    }
    const current =
      entity === 'day'
        ? dayRecord(book.id, k.id)
        : (collection<Entity>(op.collection).find((e) => e.id === op.id) ?? null)
    if ((current?.version ?? 0) !== (op.after?.version ?? 0)) {
      skipped.push(skippedOf(k, 'conflict'))
      continue
    }
    if (!op.before && current) moveToTrash(op.collection, current, by)
    if (op.before && !op.after) takeFromTrash(op.collection, op.id)
    const after = op.before
      ? ({
          ...JSON.parse(JSON.stringify(op.before)),
          version: (current?.version ?? 0) + 1,
          updated_at: new Date().toISOString(),
          updated_by_member_id: by,
        } as Entity)
      : null
    ops.push({
      collection: op.collection,
      id: op.id,
      action: !after ? 'delete' : current ? 'update' : 'create',
      before: current,
      after,
    })
  }
  const id = ops.length > 0 ? commit(book.id, ops) : null
  return { change_set_id: id, restored: ops.length, skipped }
}

/** 整版恢复: save a snapshot of now, then restore every difference in the chosen scopes. */
export function restoreSnapshot(book: Book, from: StoredSnapshot, scopes: RestoreScope[], by: string): RestoreResult {
  const keys = new Set(scopes.flatMap((s) => SCOPE_KEYS[s]))
  const diff = compareResult(book, from, null, false)
  const wanted = diff.sections
    .flatMap((s) => s.entries)
    .map(keyOfEntry)
    .filter((k): k is RestoreKey => k !== null && keys.has(KEY_OF[k.entity]))
  const pre = createSnapshot(book, { kind: 'auto_restore', name: null, by })
  const result = restoreKeys(book, from, wanted, by)
  const cs = result.change_set_id ? db.changeSets.find((c) => c.id === result.change_set_id) : undefined
  if (cs) {
    cs.pre_snapshot_id = pre.id
    pre.change_set_id = cs.id
  }
  return result
}
