import { HttpResponse, http } from 'msw'
import type { RestoreResult, RestoreScope } from '@/api/history.types'
import type { Book } from '@/api/types'
import { db } from '../db'
import {
  bookSnapshots,
  compareResult,
  createSnapshot,
  defaultFrom,
  findSnapshot,
  restoreEntries,
  restoreSnapshot,
  setFinal,
  viewSnapshot,
} from '../history'
import { withOps } from './changes'
import { api, apiError, guardBook, guardSession, guardWrite, latency, readBody, written } from '../http'

const SCOPES: RestoreScope[] = ['itinerary', 'bookings', 'ledger', 'pages']
const NAME_MAX = 40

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
  const id = result.change_set?.id ?? null
  return id ? written(result, id) : HttpResponse.json(result)
}

function changeSetOf(id: string | null) {
  const cs = id ? db.changeSets.find((c) => c.id === id) : undefined
  return cs ? withOps(cs) : null
}

const snapshotHandlers = [
  http.get(api('/books/:bookId/snapshots'), async ({ params }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const items = bookSnapshots(r.book.id).map((s) => viewSnapshot(s, r.book))
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.post(api('/books/:bookId/snapshots'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const final = body.final === true
    const name = typeof body.name === 'string' ? body.name.trim() : ''
    if (name.length > NAME_MAX || (!name && !final)) return apiError('invalid_request', { fields: ['name'] })
    const snap = createSnapshot(r.book, { kind: final ? 'final' : 'manual', name: name || null, by: r.book.me, final })
    return HttpResponse.json(viewSnapshot(snap, r.book), { status: 201 })
  }),

  http.post(api('/books/:bookId/snapshots/:id/set-final'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const snap = findSnapshot(r.book.id, String(params.id))
    if (!snap) return apiError('not_found')
    if (!snap.is_current_final) setFinal(r.book.id, snap, r.book.me)
    return HttpResponse.json(viewSnapshot(snap, r.book))
  }),

  http.post(api('/books/:bookId/snapshots/:id/restore'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const snap = findSnapshot(r.book.id, String(params.id))
    if (!snap) return apiError('not_found')
    const body = await readBody(request)
    const scopes = Array.isArray(body.scopes) ? body.scopes : []
    const valid = scopes.length > 0 && scopes.every((s): s is RestoreScope => SCOPES.includes(s as RestoreScope))
    if (!valid) return apiError('invalid_request', { fields: ['scopes'] })
    const { changeSetId, results, preSnapshotId } = restoreSnapshot(r.book, snap, scopes, r.book.me)
    return restoreAnswer({ change_set: changeSetOf(changeSetId), results, pre_snapshot_id: preSnapshotId })
  }),
]

const compareHandlers = [
  http.get(api('/books/:bookId/compare'), async ({ params, request }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const fromId = q.get('from')
    const toId = q.get('to') ?? 'now'
    const from = fromId ? findSnapshot(r.book.id, fromId) : defaultFrom(r.book.id)
    const to = toId === 'now' ? null : findSnapshot(r.book.id, toId)
    if (!from || to === undefined) return apiError('not_found')
    return HttpResponse.json(compareResult(r.book, from, to, q.get('via_ai_only') === 'true'))
  }),

  http.post(api('/books/:bookId/compare/restore'), async ({ params, request }) => {
    const r = await writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const from = typeof body.from === 'string' ? findSnapshot(r.book.id, body.from) : undefined
    const raw = Array.isArray(body.entries) ? (body.entries as unknown[]) : []
    const entries = raw.flatMap((e) => {
      if (!e || typeof e !== 'object') return []
      const { id, version } = e as Record<string, unknown>
      if (typeof id !== 'string' || !(typeof version === 'number' || version === null)) return []
      return [{ id, version }]
    })
    if (entries.length === 0 || entries.length !== raw.length)
      return apiError('invalid_request', { fields: ['entries'] })
    if (!from) return apiError('not_found')
    const { changeSetId, results } = restoreEntries(r.book, from, entries, r.book.me)
    return restoreAnswer({ change_set: changeSetOf(changeSetId), results, pre_snapshot_id: null })
  }),
]

export const historyHandlers = [...snapshotHandlers, ...compareHandlers]
