import { HttpResponse, http } from 'msw'
import type { Book, Booking, ChangeAction, ChangeOp, ChangeSet, FieldChange, Item, Leg, Member } from '@/api/types'
import { collection, commit, db, findBook, moveToTrash, type Collection, type MockDb, type WriteOp } from '../db'
import { CHANGE_OP_SEEDS } from '../fixtures/sampleChanges'
import { api, apiError, guardBook, guardSession, guardWrite, latency, readBody, written } from '../http'

type Entity = Item | Leg | Booking | Member | Book

/** Entity kinds on the wire are singular (contract v0.2 TrashEntry.entity). */
const KIND: Record<Collection, string> = {
  items: 'item',
  legs: 'leg',
  bookings: 'booking',
  members: 'member',
  books: 'book',
}
const TRASHABLE: Record<string, Collection> = { item: 'items', leg: 'legs', booking: 'bookings' }
const META = new Set(['id', 'book_id', 'version', 'created_at', 'updated_at', 'updated_by_member_id'])
const PAGE_SIZE = 20
const TRASH_DAYS = 30

/** One operation of a change set, with both sides (derived from db.undo). */
interface OpState {
  collection: Collection
  id: string
  before: Entity | null
  after: Entity | null
}

/** Mock-only state that db.ts does not keep: held operations and per-op revert flags. */
interface ChangeState {
  pending: Map<string, OpState[]>
  reverted: Map<string, Set<number>>
}

const states = new WeakMap<MockDb, ChangeState>()

/**
 * A web save or a revert: the server writes no sentence (AGENTS.md 红线 9), so
 * `summary` is null and the page phrases the line from its operations.
 * (db.ts's `commit` still types `summary` as a string, hence the cast.)
 */
export function commitWeb(bookId: string, ops: WriteOp[], joinChangeSet?: string | null): string {
  const id = commit(bookId, '', ops, joinChangeSet)
  const cs = db.changeSets.find((c) => c.id === id)
  if (cs && cs.summary === '') (cs as { summary: string | null }).summary = null
  return id
}

const find = (name: Collection, id: string): Entity | null => collection<Entity>(name).find((e) => e.id === id) ?? null

/** Install the fixture's operations into this db the first time they are needed. */
function state(): ChangeState {
  const existing = states.get(db)
  if (existing) return existing
  const s: ChangeState = { pending: new Map(), reverted: new Map() }
  for (const seed of CHANGE_OP_SEEDS) {
    const current = find(seed.collection, seed.id)
    if (!current) continue
    if (seed.after !== undefined) {
      const after = seed.after === null ? null : ({ ...current, ...seed.after } as Entity)
      s.pending.set(seed.changeSetId, [
        ...(s.pending.get(seed.changeSetId) ?? []),
        { collection: seed.collection, id: seed.id, before: current, after },
      ])
    } else {
      const before = seed.before === null ? null : ({ ...current, ...seed.before } as Entity)
      const list = db.undo.get(seed.changeSetId) ?? []
      db.undo.set(seed.changeSetId, [...list, { collection: seed.collection, id: seed.id, before }])
    }
  }
  states.set(db, s)
  return s
}

/** Newest first; `commit` unshifts, so a lower index wins a tie. */
function newerFirst(a: ChangeSet, b: ChangeSet): number {
  if (a.created_at !== b.created_at) return a.created_at < b.created_at ? 1 : -1
  return db.changeSets.indexOf(a) - db.changeSets.indexOf(b)
}

/** Change sets made after `cs`, oldest first. */
function laterThan(cs: ChangeSet): ChangeSet[] {
  return db.changeSets
    .filter((c) => c.book_id === cs.book_id && c !== cs && newerFirst(c, cs) < 0)
    .sort((a, b) => newerFirst(b, a))
}

function touchedLater(cs: ChangeSet, op: { collection: Collection; id: string }) {
  for (const later of laterThan(cs)) {
    const hit = (db.undo.get(later.id) ?? []).find((u) => u.collection === op.collection && u.id === op.id)
    if (hit) return hit
  }
  return undefined
}

function opsOf(cs: ChangeSet): OpState[] {
  const s = state()
  if (cs.status === 'held' || cs.status === 'discarded') return s.pending.get(cs.id) ?? []
  return (db.undo.get(cs.id) ?? []).map((u) => {
    const next = touchedLater(cs, u)
    const after = next ? (next.before as Entity | null) : find(u.collection, u.id)
    return { collection: u.collection, id: u.id, before: u.before as Entity | null, after }
  })
}

function fieldsOf(before: Entity | null, after: Entity | null): FieldChange[] {
  if (!before || !after) return []
  const b = before as unknown as Record<string, unknown>
  const a = after as unknown as Record<string, unknown>
  const names = [...new Set([...Object.keys(b), ...Object.keys(a)])].filter((k) => !META.has(k))
  return names
    .filter((k) => JSON.stringify(b[k] ?? null) !== JSON.stringify(a[k] ?? null))
    .map((name) => ({ name, before: b[name] ?? null, after: a[name] ?? null }))
}

function actionOf(op: OpState, fields: FieldChange[]): ChangeAction {
  if (!op.before) return 'create'
  if (!op.after) return 'delete'
  if (op.collection === 'items' && fields.length > 0 && fields.every((f) => f.name === 'date' || f.name === 'sort'))
    return 'move'
  return 'update'
}

/** The entity's own title (user text), or null for things without one, such as legs. */
function titleOf(e: Entity | null): string | null {
  if (!e) return null
  if ('title' in e && typeof e.title === 'string') return e.title
  if ('name' in e && typeof e.name === 'string') return e.name
  return null
}

const opId = (cs: ChangeSet, i: number) => `${cs.id}-${i}`

function isReverted(cs: ChangeSet, i: number): boolean {
  return cs.status === 'reverted' || (state().reverted.get(cs.id)?.has(i) ?? false)
}

function detail(cs: ChangeSet): ChangeSet {
  const ops = opsOf(cs).map((op, i) => {
    const fields = fieldsOf(op.before, op.after)
    return {
      id: opId(cs, i),
      entity: KIND[op.collection],
      entity_id: op.id,
      action: actionOf(op, fields),
      title: titleOf(op.after ?? op.before),
      fields,
      reverted: isReverted(cs, i),
    }
  })
  // ChangeOp.title is `string | null` in contract v0.2; types.ts still says string.
  return { ...cs, ops: ops as unknown as ChangeOp[] }
}

function put(name: Collection, id: string, next: Entity | null): void {
  const list = collection<Entity>(name)
  const i = list.findIndex((e) => e.id === id)
  if (next === null) {
    if (i >= 0) list.splice(i, 1)
  } else if (i >= 0) list[i] = next
  else list.push(next)
}

function takeFromTrash(name: Collection, id: string): void {
  db.trash = db.trash.filter((t) => !(t.entity === name && t.value.id === id))
}

/** The write that undoes one operation, or null when it was changed since. */
function undoWrite(cs: ChangeSet, op: OpState, now: string): WriteOp | null {
  if (touchedLater(cs, op)) return null
  const current = find(op.collection, op.id)
  const restored = op.before
    ? ({ ...op.before, version: (current?.version ?? op.before.version) + 1, updated_at: now } as Entity)
    : null
  if (!restored && current) moveToTrash(op.collection, current)
  if (restored && !current) takeFromTrash(op.collection, op.id)
  const action: ChangeAction = !restored ? 'delete' : current ? 'update' : 'create'
  return {
    collection: op.collection,
    id: op.id,
    action,
    title: titleOf(restored ?? current) ?? '',
    before: current,
    after: restored,
  }
}

export interface MockRevertOutcome {
  op_id: string
  outcome: 'reverted' | 'skipped'
  reason: 'changed_since' | null
}

function revertOps(cs: ChangeSet, opIds: string[] | null) {
  const s = state()
  const ops = opsOf(cs)
  const now = new Date().toISOString()
  const flags = s.reverted.get(cs.id) ?? new Set<number>()
  const writes: WriteOp[] = []
  const results: MockRevertOutcome[] = []
  ops.forEach((op, i) => {
    if (isReverted(cs, i) || (opIds && !opIds.includes(opId(cs, i)))) return
    const w = undoWrite(cs, op, now)
    if (!w) return results.push({ op_id: opId(cs, i), outcome: 'skipped', reason: 'changed_since' })
    writes.push(w)
    flags.add(i)
    results.push({ op_id: opId(cs, i), outcome: 'reverted', reason: null })
  })
  s.reverted.set(cs.id, flags)
  const all = ops.every((_, i) => flags.has(i))
  if (flags.size > 0) cs.status = all ? 'reverted' : 'partially_reverted'
  const id = writes.length > 0 ? commitWeb(cs.book_id, writes) : null
  return { id, results }
}

function confirmHeld(cs: ChangeSet): void {
  const ops = state().pending.get(cs.id) ?? []
  const now = new Date().toISOString()
  const undo = ops.map((op) => {
    const current = find(op.collection, op.id)
    const next = op.after ? ({ ...op.after, version: (current?.version ?? 0) + 1, updated_at: now } as Entity) : null
    if (!next && current) moveToTrash(op.collection, current)
    put(op.collection, op.id, next)
    return { collection: op.collection, id: op.id, before: current }
  })
  db.undo.set(cs.id, undo)
  cs.status = 'applied'
}

function findSet(bookId: unknown, csId: unknown): ChangeSet | undefined {
  return db.changeSets.find((c) => c.id === csId && c.book_id === bookId)
}

const listHandlers = [
  http.get(api('/books/:bookId/changes'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const limit = Math.min(Math.max(Number(q.get('limit')) || PAGE_SIZE, 1), 100)
    const status = q.get('status')
    const all = db.changeSets
      .filter((c) => c.book_id === r.book.id && (!status || c.status === status))
      .sort(newerFirst)
    const cursor = q.get('cursor')
    const start = cursor ? all.findIndex((c) => c.id === cursor) + 1 : 0
    const page = all.slice(start, start + limit)
    const more = start + limit < all.length
    const items = page.map(({ ops: _ops, ...rest }) => rest)
    return HttpResponse.json({ items, next_cursor: more ? (page[page.length - 1]?.id ?? null) : null })
  }),

  http.get(api('/books/:bookId/changes/:csId'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const cs = findSet(r.book.id, params.csId)
    if (!cs) return apiError('not_found')
    return HttpResponse.json(detail(cs))
  }),
]

const writeHandlers = [
  http.post(api('/books/:bookId/changes/:csId/revert'), async ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const cs = findSet(r.book.id, params.csId)
    if (!cs) return apiError('not_found')
    if (cs.status === 'held' || cs.status === 'discarded') return apiError('rule_violation', { rule: 'not_applied' })
    const body = await readBody(request)
    const opIds = Array.isArray(body.op_ids) ? body.op_ids.filter((x): x is string => typeof x === 'string') : null
    const { id, results } = revertOps(cs, opIds)
    const created = id ? (db.changeSets.find((c) => c.id === id) ?? null) : null
    const payload = { change_set: created, results }
    return id ? written(payload, id) : HttpResponse.json(payload)
  }),

  ...(['confirm', 'discard'] as const).map((action) =>
    http.post(api(`/books/:bookId/changes/:csId/${action}`), async ({ params, request }) => {
      await latency()
      const blocked = guardWrite(request)
      if (blocked) return blocked
      const r = guardBook(String(params.bookId), true)
      if ('error' in r) return r.error
      const cs = findSet(r.book.id, params.csId)
      if (!cs) return apiError('not_found')
      // Only the person whose AI made the group may decide (product design §9.5).
      if (cs.actor.member_id !== findBook(r.book.id)?.me) return apiError('forbidden')
      if (cs.status !== 'held') return apiError('rule_violation', { rule: 'not_held' })
      if (action === 'confirm') confirmHeld(cs)
      else cs.status = 'discarded'
      return action === 'confirm' ? written(cs, cs.id) : HttpResponse.json(cs)
    }),
  ),
]

const trashHandlers = [
  http.get(api('/books/:bookId/trash'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const since = new Date(Date.now() - TRASH_DAYS * 86_400_000).toISOString()
    const items = db.trash
      .filter((t) => t.value.book_id === r.book.id && t.deleted_at >= since)
      .sort((a, b) => (a.deleted_at < b.deleted_at ? 1 : -1))
      .map((t) => ({
        entity: KIND[t.entity],
        id: t.value.id,
        title: titleOf(t.value),
        deleted_at: t.deleted_at,
        expires_at: new Date(Date.parse(t.deleted_at) + TRASH_DAYS * 86_400_000).toISOString(),
        // db.ts does not record who deleted; in the mock it is always the viewer.
        deleted_by_member_id: r.book.me,
      }))
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.post(api('/books/:bookId/trash/:entity/:id/restore'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const name = TRASHABLE[String(params.entity)]
    const entry = db.trash.find((t) => t.entity === name && t.value.id === params.id && t.value.book_id === r.book.id)
    if (!name || !entry) return apiError('not_found')
    if (find(name, entry.value.id)) return apiError('rule_violation', { rule: 'already_exists' })
    takeFromTrash(name, entry.value.id)
    const cs = commitWeb(r.book.id, [
      {
        collection: name,
        id: entry.value.id,
        action: 'create',
        title: titleOf(entry.value) ?? '',
        before: null,
        after: entry.value,
      },
    ])
    return written(entry.value, cs)
  }),
]

export const changeHandlers = [...listHandlers, ...writeHandlers, ...trashHandlers]
