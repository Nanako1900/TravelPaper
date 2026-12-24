import { HttpResponse, http } from 'msw'
import type { SkippedOp } from '@/api/history.types'
import type {
  ChangeAction,
  ChangeEntity,
  ChangeOp,
  ChangeSet,
  Expense,
  FieldChange,
  Journal,
  TrashEntity,
} from '@/api/types'
import {
  collection,
  commit,
  db,
  findBook,
  moveToTrash,
  put,
  takeFromTrash,
  type Collection,
  type DayRecord,
  type Entity,
  type OpRecord,
} from '../db'
import { hiddenAttachment } from '../attachments'
import type { StoredChangeSet } from '../fixtures/sampleChanges'
import { api, apiError, guardBook, guardSession, guardWrite, latency, paginate, readBody, written } from '../http'

/** Entity kinds on the wire are singular (data-model.md ChangeSet.ops). */
const KIND: Record<Collection, ChangeEntity> = {
  items: 'item',
  legs: 'leg',
  bookings: 'booking',
  members: 'member',
  books: 'book',
  expenses: 'expense',
  transfers: 'transfer',
  rates: 'rate',
  days: 'day',
  attachments: 'attachment',
  pages: 'page',
  journals: 'journal',
}
const TRASHABLE: Partial<Record<string, Collection>> = {
  item: 'items',
  leg: 'legs',
  booking: 'bookings',
  expense: 'expenses',
  attachment: 'attachments',
  page: 'pages',
}
const IN_TRASH = new Set<Collection>(Object.values(TRASHABLE).filter((c): c is Collection => Boolean(c)))
// Bookkeeping and computed fields (attachment ids, file addresses) are not changes of their own.
const META = new Set([
  'id',
  'book_id',
  'version',
  'created_at',
  'updated_at',
  'updated_by_member_id',
  'attachment_ids',
  'urls',
])
const PAGE_SIZE = 20
/** api.md: the list carries at most the first 20 operations of each set. */
const LIST_OPS = 20
const TRASH_DAYS = 30

const find = (name: Collection, id: string): Entity | null => collection<Entity>(name).find((e) => e.id === id) ?? null

/** Newest first; `commit` unshifts, so a lower index wins a tie. */
function newerFirst(a: StoredChangeSet, b: StoredChangeSet): number {
  if (a.created_at !== b.created_at) return a.created_at < b.created_at ? 1 : -1
  return db.changeSets.indexOf(a) - db.changeSets.indexOf(b)
}

/** Did a change set made after `cs` touch this entity? Then undoing `cs` there is skipped. */
function touchedLater(cs: StoredChangeSet, op: { collection: Collection; id: string }): boolean {
  return db.changeSets.some(
    (later) =>
      later.book_id === cs.book_id &&
      later !== cs &&
      newerFirst(later, cs) < 0 &&
      (db.ops.get(later.id) ?? []).some((u) => u.collection === op.collection && u.id === op.id),
  )
}

function recordsOf(cs: StoredChangeSet): OpRecord[] {
  if (cs.status === 'held' || cs.status === 'discarded') return db.held.get(cs.id) ?? []
  return db.ops.get(cs.id) ?? []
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

/** The entity's own title (user text), or null for things without one, such as legs. */
function titleOf(e: Entity | null): string | null {
  if (!e) return null
  if ('title' in e && typeof e.title === 'string') return e.title
  if ('name' in e && typeof e.name === 'string') return e.name
  if ('description' in e) return e.description
  if ('currency' in e && typeof e.currency === 'string') return e.currency
  if ('filename' in e) return e.filename
  return null
}

const opId = (cs: StoredChangeSet, i: number) => `${cs.id}-${i}`

function isReverted(cs: StoredChangeSet, i: number): boolean {
  return cs.status === 'reverted' || (db.revertedOps.get(cs.id)?.has(i) ?? false)
}

/** The change set as the API returns it, with at most `limit` operations. */
/** Someone else's personal expense: only its payer may see it, here too (AGENTS.md 红线 5). */
function hiddenFrom(op: OpRecord, viewer: string | undefined): boolean {
  const e = (op.after ?? op.before) as Expense | null
  if (op.collection === 'attachments') return hiddenAttachment(op.after ?? op.before, viewer)
  return op.collection === 'expenses' && e?.split.mode === 'personal' && e.payers[0]?.member_id !== viewer
}

function allHidden(cs: StoredChangeSet, viewer: string): boolean {
  const ops = recordsOf(cs)
  return ops.length > 0 && ops.every((op) => hiddenFrom(op, viewer))
}

export function withOps(cs: StoredChangeSet, limit = Infinity): ChangeSet {
  const viewer = findBook(cs.book_id)?.me
  const ops: ChangeOp[] = recordsOf(cs)
    .map((op, i) => ({ op, i }))
    .filter(({ op }) => !hiddenFrom(op, viewer))
    .slice(0, limit)
    .map(({ op, i }) => ({
      id: opId(cs, i),
      entity: KIND[op.collection],
      // A day has no id; its operation names the date instead (data-model.md ChangeSet.ops).
      entity_id: op.collection === 'days' ? null : op.id,
      // A 手记 has no title; its operation names its day too.
      ...(op.collection === 'days' || op.collection === 'journals'
        ? { date: ((op.after ?? op.before) as DayRecord | Journal | null)?.date ?? null }
        : {}),
      action: op.action,
      title: titleOf(op.after ?? op.before),
      fields: fieldsOf(op.before, op.after),
      reverted: isReverted(cs, i),
    }))
  return { ...cs, ops }
}

const confirmed = (e: Entity | null | undefined) =>
  (e as { status?: unknown } | null | undefined)?.status === 'confirmed'

/**
 * The write that undoes one operation, or null when it was changed since.
 * Like the server, a confirmed transfer (or its confirmation) is never
 * undone: that one is skipped as `changed_since`.
 */
function undoWrite(cs: StoredChangeSet, op: OpRecord, now: string, by: string): OpRecord | null {
  if (touchedLater(cs, op)) return null
  const current = find(op.collection, op.id)
  if (op.collection === 'transfers' && (confirmed(current) || confirmed(op.before))) return null
  const restored = op.before
    ? ({
        ...op.before,
        // Like the server, the deletion was a version too.
        version: (current?.version ?? op.before.version + 1) + 1,
        updated_at: now,
        updated_by_member_id: by,
      } as Entity)
    : null
  if (!restored && current) moveToTrash(op.collection, current, by)
  if (restored && !current) takeFromTrash(op.collection, op.id)
  const action: ChangeAction = !restored ? 'delete' : current ? 'update' : 'create'
  return { collection: op.collection, id: op.id, action, before: current, after: restored }
}

function revertOps(cs: StoredChangeSet, opIds: string[] | null, by: string) {
  const ops = recordsOf(cs)
  const now = new Date().toISOString()
  const flags = db.revertedOps.get(cs.id) ?? new Set<number>()
  const writes: OpRecord[] = []
  const results: { op_id: string; outcome: 'reverted' | 'skipped'; reason: 'changed_since' | null }[] = []
  ops.forEach((op, i) => {
    if (isReverted(cs, i) || (opIds && !opIds.includes(opId(cs, i)))) return
    const w = undoWrite(cs, op, now, by)
    if (!w) return results.push({ op_id: opId(cs, i), outcome: 'skipped', reason: 'changed_since' })
    writes.push(w)
    flags.add(i)
    results.push({ op_id: opId(cs, i), outcome: 'reverted', reason: null })
  })
  db.revertedOps.set(cs.id, flags)
  const all = ops.every((_, i) => flags.has(i))
  if (flags.size > 0) cs.status = all ? 'reverted' : 'partially_reverted'
  const id = writes.length > 0 ? commit(cs.book_id, writes) : null
  return { id, results }
}

/**
 * Apply a held set's operations on top of the current state, each with a
 * version check: one whose content someone changed after the AI read it is
 * skipped (`changed_since`). Like the server, the applied ones become the
 * set's operations (so `op_count` is how many took effect) and an AI summary
 * is dropped when anything was skipped; when none could be applied the set
 * ends up discarded and keeps every proposed operation.
 */
function confirmHeld(cs: StoredChangeSet): SkippedOp[] {
  const now = new Date().toISOString()
  const by = cs.actor.member_id
  const applied: OpRecord[] = []
  const skipped: SkippedOp[] = []
  ;(db.held.get(cs.id) ?? []).forEach((op, i) => {
    const current = find(op.collection, op.id)
    const stale = op.before ? current?.version !== op.before.version : current !== null
    if (stale) return skipped.push({ op_id: opId(cs, i), outcome: 'skipped', reason: 'changed_since' })
    const next = op.after
      ? ({ ...op.after, version: (current?.version ?? 0) + 1, updated_at: now, updated_by_member_id: by } as Entity)
      : null
    if (!next && current) moveToTrash(op.collection, current, by)
    put(op.collection, op.id, next)
    applied.push({ ...op, before: current, after: next })
  })
  if (applied.length > 0) {
    db.ops.set(cs.id, applied)
    cs.op_count = applied.length
    if (skipped.length > 0) cs.summary = null
  }
  cs.status = applied.length > 0 ? 'applied' : 'discarded'
  return skipped
}

function findSet(bookId: unknown, csId: unknown): StoredChangeSet | undefined {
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
      .filter((c) => c.book_id === r.book.id && (!status || c.status === status) && !allHidden(c, r.book.me))
      .sort(newerFirst)
    const cursor = q.get('cursor')
    const start = cursor ? all.findIndex((c) => c.id === cursor) + 1 : 0
    const page = all.slice(start, start + limit)
    const more = start + limit < all.length
    const items = page.map((cs) => withOps(cs, LIST_OPS))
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
    return HttpResponse.json(withOps(cs))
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
    const { id, results } = revertOps(cs, opIds, r.book.me)
    const created = id ? db.changeSets.find((c) => c.id === id) : undefined
    const payload = { change_set: created ? withOps(created) : null, results }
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
      if (action === 'discard') {
        cs.status = 'discarded'
        return written(withOps(cs), cs.id)
      }
      // The answer is the group itself (openapi ChangeSet), with `skipped` only when something was.
      const skipped = confirmHeld(cs)
      return written({ ...withOps(cs), ...(skipped.length > 0 ? { skipped } : {}) }, cs.id)
    }),
  ),
]

const trashHandlers = [
  http.get(api('/books/:bookId/trash'), async ({ params, request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const since = new Date(Date.now() - TRASH_DAYS * 86_400_000).toISOString()
    const items = db.trash
      .filter((t) => IN_TRASH.has(t.entity) && t.value.book_id === r.book.id && t.deleted_at >= since)
      // Someone else's personal expense and private attachments stay out of my trash too.
      .filter(
        (t) =>
          !hiddenFrom(
            { collection: t.entity, id: t.value.id, action: 'delete', before: t.value, after: null },
            r.book.me,
          ),
      )
      .sort((a, b) => (a.deleted_at < b.deleted_at ? 1 : -1))
      .map((t) => ({
        entity: KIND[t.entity] as TrashEntity,
        id: t.id,
        entity_id: t.value.id,
        title: titleOf(t.value),
        deleted_at: t.deleted_at,
        expires_at: new Date(Date.parse(t.deleted_at) + TRASH_DAYS * 86_400_000).toISOString(),
        deleted_by_member_id: t.deleted_by_member_id,
      }))
    return paginate(request, items, (t) => t.id, 'not_found')
  }),

  // `trash_id` names one deletion, so a stale page cannot restore a later deletion of the same thing.
  http.post(api('/books/:bookId/trash/:trashId/restore'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const entry = db.trash.find((t) => t.id === params.trashId && t.value.book_id === r.book.id)
    if (!entry || !IN_TRASH.has(entry.entity)) return apiError('not_found')
    const hidden = {
      collection: entry.entity,
      id: entry.value.id,
      action: 'delete' as const,
      before: entry.value,
      after: null,
    }
    if (hiddenFrom(hidden, r.book.me)) return apiError('not_found')
    if (find(entry.entity, entry.value.id)) return apiError('rule_violation', { rule: 'already_exists' })
    db.trash = db.trash.filter((t) => t.id !== entry.id)
    const cs = commit(r.book.id, [
      { collection: entry.entity, id: entry.value.id, action: 'create', before: null, after: entry.value },
    ])
    return written(entry.value, cs)
  }),
]

export const changeHandlers = [...listHandlers, ...writeHandlers, ...trashHandlers]
