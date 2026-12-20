import { HttpResponse, http } from 'msw'
import type { RestoreResult, RestoreScope } from '@/api/history.types'
import type { Book } from '@/api/types'
import { db } from '../db'
import {
  bookSnapshots,
  compareResult,
  createSnapshot,
  currentVersion,
  findSnapshot,
  isMockEntity,
  restoreCurrent,
  restoreGroup,
  restoreOne,
  restoreSnapshot,
  setFinal,
  viewSnapshot,
  type RestoreKey,
} from '../history'
import { api, apiError, guardBook, guardSession, guardWrite, ifMatch, latency, readBody, written } from '../http'

const SCOPES: RestoreScope[] = ['itinerary', 'bookings', 'ledger', 'pages']
/** openapi Title: 1–80 characters, not only spaces. */
const TITLE_MAX = 80
const ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
const DATE = /^\d{4}-\d{2}-\d{2}$/

async function readable(bookId: unknown): Promise<{ book: Book } | { error: Response }> {
  await latency()
  const blocked = guardSession()
  if (blocked) return { error: blocked }
  return guardBook(String(bookId))
}

async function writable(request: Request, bookId: unknown): Promise<{ book: Book } | { error: Response }> {
  await latency()
  const blocked = guardWrite(request)
  if (blocked) return { error: blocked }
  return guardBook(String(bookId), true)
}

function restoreAnswer(result: RestoreResult) {
  return result.change_set_id ? written(result, result.change_set_id) : HttpResponse.json(result)
}

const isTitle = (v: unknown): v is string => typeof v === 'string' && v.length <= TITLE_MAX && /\S/.test(v)
const onlyKeys = (body: Record<string, unknown>, allowed: string[]) =>
  Object.keys(body).every((k) => allowed.includes(k))

/** `limit` as the server reads it: default 20, 1–100, digits only; null when invalid. */
function pageLimit(q: URLSearchParams): number | null {
  const raw = q.get('limit')
  if (raw === null) return 20
  const n = Number(raw)
  return /^\d+$/.test(raw) && n >= 1 && n <= 100 ? n : null
}

const snapshotHandlers = [
  http.get(api('/books/:bookId/snapshots'), async ({ params, request }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const limit = pageLimit(q)
    if (limit === null) return apiError('invalid_request', { fields: ['limit'] })
    const all = bookSnapshots(r.book.id)
    const cursor = q.get('cursor')
    const start = cursor ? all.findIndex((s) => s.id === cursor) + 1 : 0
    const page = all.slice(start, start + limit)
    const more = start + limit < all.length
    return HttpResponse.json({
      items: page.map((s) => viewSnapshot(s, r.book)),
      next_cursor: more ? (page[page.length - 1]?.id ?? null) : null,
    })
  }),

  // CreateSnapshotInput: `name`, and `final` (a boolean, default false). `final: true` saves it as the
  // 定稿 at once, with no extra manual copy (0.7.0). The mock keeps snapshots outside change sets, so
  // unlike the server it sends no X-Change-Set and the save cannot be undone here.
  http.post(api('/books/:bookId/snapshots'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    if (!onlyKeys(body, ['name', 'final'])) return apiError('invalid_request', { fields: ['body'] })
    if ('final' in body && typeof body.final !== 'boolean') return apiError('invalid_request', { fields: ['final'] })
    if (!isTitle(body.name)) return apiError('invalid_request', { fields: ['name'] })
    if (body.final === true) {
      const current = createSnapshot(r.book, { kind: 'manual', name: body.name, by: r.book.me })
      const snap = setFinal(r.book, current, body.name, r.book.me)
      db.snapshots = db.snapshots.filter((s) => s.id !== current.id)
      return HttpResponse.json(viewSnapshot(snap, r.book), { status: 201 })
    }
    const snap = createSnapshot(r.book, { kind: 'manual', name: body.name, by: r.book.me })
    return HttpResponse.json(viewSnapshot(snap, r.book), { status: 201 })
  }),

  // A new `final` snapshot copied from the source. An unnamed source needs `name`.
  http.post(api('/books/:bookId/snapshots/:id/set-final'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const source = findSnapshot(r.book.id, String(params.id))
    if (!source) return apiError('not_found')
    const body = await readBody(request)
    if (!onlyKeys(body, ['name']) || ('name' in body && !isTitle(body.name)))
      return apiError('invalid_request', { fields: ['name'] })
    const name = (body.name as string | undefined) ?? source.name
    if (!name) return apiError('invalid_request', { fields: ['name'] })
    const snap = setFinal(r.book, source, name, r.book.me)
    return HttpResponse.json(viewSnapshot(snap, r.book), { status: 201 })
  }),

  http.post(api('/books/:bookId/snapshots/:id/restore'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const snap = findSnapshot(r.book.id, String(params.id))
    if (!snap) return apiError('not_found')
    const body = await readBody(request)
    if (!onlyKeys(body, ['scopes'])) return apiError('invalid_request', { fields: ['body'] })
    const scopes = 'scopes' in body ? body.scopes : ['itinerary', 'bookings', 'pages']
    const valid =
      Array.isArray(scopes) &&
      scopes.length > 0 &&
      new Set(scopes).size === scopes.length &&
      scopes.every((s): s is RestoreScope => SCOPES.includes(s as RestoreScope))
    if (!valid) return apiError('invalid_request', { fields: ['scopes'] })
    return restoreAnswer(restoreSnapshot(r.book, snap, scopes, r.book.me))
  }),
]

/** One difference's address from a RestoreDifferenceInput body; a 400 response when it is not one. */
function parseOne(body: Record<string, unknown>): RestoreKey | Response {
  if (typeof body.from !== 'string' || !ID.test(body.from)) return apiError('invalid_request', { fields: ['from'] })
  if ('field' in body) return apiError('invalid_request', { fields: ['field'] }) // not offered on the page
  const entity = body.entity
  if (!isMockEntity(entity)) return apiError('invalid_request', { fields: ['entity'] })
  if (entity === 'day') {
    if (!onlyKeys(body, ['from', 'entity', 'date']) || typeof body.date !== 'string' || !DATE.test(body.date))
      return apiError('invalid_request', { fields: ['date'] })
    return { entity, id: body.date }
  }
  if (
    !onlyKeys(body, ['from', 'entity', 'entity_id']) ||
    typeof body.entity_id !== 'string' ||
    !ID.test(body.entity_id)
  )
    return apiError('invalid_request', { fields: ['entity_id'] })
  return { entity, id: body.entity_id }
}

const compareHandlers = [
  http.get(api('/books/:bookId/compare'), async ({ params, request }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const fromId = q.get('from')
    const toId = q.get('to') ?? 'now'
    const ai = q.get('via_ai_only')
    if (!fromId || !ID.test(fromId)) return apiError('invalid_request', { fields: ['from'] })
    if (toId !== 'now' && !ID.test(toId)) return apiError('invalid_request', { fields: ['to'] })
    if (ai !== null && ai !== 'true' && ai !== 'false') return apiError('invalid_request', { fields: ['via_ai_only'] })
    const from = findSnapshot(r.book.id, fromId)
    const to = toId === 'now' ? null : findSnapshot(r.book.id, toId)
    if (!from || to === undefined) return apiError('not_found')
    return HttpResponse.json(compareResult(r.book, from, to, ai === 'true'))
  }),

  // RestoreDifferenceInput: one thing from a snapshot (If-Match required) or a whole change set (no If-Match).
  http.post(api('/books/:bookId/compare/restore'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const version = ifMatch(request)
    if ('change_set_id' in body) {
      if (!onlyKeys(body, ['change_set_id']) || typeof body.change_set_id !== 'string' || !ID.test(body.change_set_id))
        return apiError('invalid_request', { fields: ['change_set_id'] })
      if (request.headers.has('If-Match')) return apiError('invalid_request', { fields: ['If-Match'] })
      const cs = db.changeSets.find((c) => c.id === body.change_set_id && c.book_id === r.book.id)
      if (!cs) return apiError('not_found')
      if (cs.status !== 'applied' && cs.status !== 'partially_reverted')
        return apiError('rule_violation', { rule: 'not_applied' })
      return restoreAnswer(restoreGroup(r.book, cs.id, r.book.me))
    }
    const key = parseOne(body)
    if (key instanceof Response) return key
    if (version === null) return apiError('invalid_request', { fields: ['If-Match'] })
    const from = findSnapshot(r.book.id, String(body.from))
    if (!from) return apiError('not_found')
    if (version !== currentVersion(r.book, key))
      return apiError('version_conflict', { current: restoreCurrent(r.book, key) })
    return restoreAnswer(restoreOne(r.book, from, key, r.book.me))
  }),
]

export const historyHandlers = [...snapshotHandlers, ...compareHandlers]
