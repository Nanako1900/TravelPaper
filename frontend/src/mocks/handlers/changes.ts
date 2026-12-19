import { HttpResponse, http } from 'msw'
import { collection, commit, db, revert } from '../db'
import type { Collection } from '../db'
import { api, apiError, guardBook, guardSession, guardWrite, latency, written } from '../http'

const TRASHABLE: Record<string, Collection> = { items: 'items', legs: 'legs', bookings: 'bookings' }

export const changeHandlers = [
  http.get(api('/books/:bookId/changes'), async ({ params }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const r = guardBook(String(params.bookId))
    if ('error' in r) return r.error
    const items = db.changeSets.filter((c) => c.book_id === r.book.id).map(({ ops: _ops, ...rest }) => rest)
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.get(api('/books/:bookId/changes/:csId'), ({ params }) => {
    const blocked = guardSession()
    if (blocked) return blocked
    const cs = db.changeSets.find((c) => c.id === params.csId && c.book_id === params.bookId)
    if (!cs) return apiError('not_found')
    const ops = (db.undo.get(cs.id) ?? []).map((u, i) => ({
      id: `${cs.id}-${i}`,
      entity: u.collection,
      entity_id: u.id,
      action: u.before ? 'update' : 'create',
      title: u.collection,
      fields: [],
      reverted: cs.status === 'reverted',
    }))
    return HttpResponse.json({ ...cs, ops })
  }),

  http.post(api('/books/:bookId/changes/:csId/revert'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const r = guardBook(String(params.bookId), true)
    if ('error' in r) return r.error
    const id = revert(r.book.id, String(params.csId))
    if (!id) return apiError('not_found')
    const cs = db.changeSets.find((c) => c.id === id)
    return written(cs, id)
  }),

  ...(['confirm', 'discard'] as const).map((action) =>
    http.post(api(`/books/:bookId/changes/:csId/${action}`), ({ params, request }) => {
      const blocked = guardWrite(request)
      if (blocked) return blocked
      const cs = db.changeSets.find((c) => c.id === params.csId && c.book_id === params.bookId)
      if (!cs) return apiError('not_found')
      if (cs.status !== 'held') return apiError('rule_violation', { rule: 'not_held' })
      cs.status = action === 'confirm' ? 'applied' : 'discarded'
      return HttpResponse.json(cs)
    }),
  ),

  http.get(api('/books/:bookId/trash'), ({ params }) => {
    const blocked = guardSession()
    if (blocked) return blocked
    const items = db.trash.filter((t) => t.value.book_id === params.bookId)
    return HttpResponse.json({ items, next_cursor: null })
  }),

  http.post(api('/books/:bookId/trash/:entity/:id/restore'), ({ params, request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const name = TRASHABLE[String(params.entity)]
    const i = db.trash.findIndex(
      (t) => t.entity === name && t.value.id === params.id && t.value.book_id === params.bookId,
    )
    const entry = db.trash[i]
    if (!name || !entry) return apiError('not_found')
    db.trash.splice(i, 1)
    if (collection(name).some((e) => e.id === entry.value.id))
      return apiError('rule_violation', { rule: 'already_exists' })
    const cs = commit(String(params.bookId), 'restore', [
      { collection: name, id: entry.value.id, action: 'create', title: 'restore', before: null, after: entry.value },
    ])
    return written(entry.value, cs)
  }),
]
