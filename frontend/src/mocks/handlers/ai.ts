import { HttpResponse, http } from 'msw'
import type { AiConnection } from '@/api/ai.types'
import { db } from '../db'
import { api, apiError, guardSession, guardVersion, guardWrite, latency, readBody } from '../http'

type Patch = { -readonly [K in keyof AiConnection]?: AiConnection[K] }

/** Validate a PATCH body (AiConnectionPatch); null when anything is off. */
function patchOf(body: Record<string, unknown>): Patch | null {
  const allowed = ['book_ids', 'access', 'can_create_books', 'hold_changes']
  if (!Object.keys(body).every((k) => allowed.includes(k))) return null
  const patch: Patch = {}
  const myBooks = new Set(db.books.map((b) => b.id))
  if ('book_ids' in body) {
    const ids = body.book_ids
    if (!Array.isArray(ids) || ids.length > 100 || !ids.every((id) => typeof id === 'string' && myBooks.has(id)))
      return null
    patch.book_ids = [...new Set(ids as string[])]
  }
  if ('access' in body) {
    if (body.access !== 'read' && body.access !== 'write') return null
    patch.access = body.access
  }
  for (const key of ['can_create_books', 'hold_changes'] as const) {
    if (!(key in body)) continue
    if (typeof body[key] !== 'boolean') return null
    patch[key] = body[key]
  }
  return Object.keys(patch).length > 0 ? patch : null
}

/** Milestone 3: the viewer's AI connections (api.md AI 连接). Managing them is web-only. */
export const aiHandlers = [
  http.get(api('/me/ai-connections'), async ({ request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const q = new URL(request.url).searchParams
    const raw = q.get('limit')
    const limit = raw === null ? 20 : /^\d+$/.test(raw) ? Number(raw) : 0
    if (limit < 1 || limit > 100) return apiError('invalid_request', { fields: ['limit'] })
    const all = [...db.aiConnections].sort((a, b) => b.created_at.localeCompare(a.created_at))
    const cursor = q.get('cursor')
    const start = cursor ? all.findIndex((c) => c.id === cursor) + 1 : 0
    const items = all.slice(start, start + limit)
    const more = start + limit < all.length
    return HttpResponse.json({ items, next_cursor: more ? (items[items.length - 1]?.id ?? null) : null })
  }),

  http.patch(api('/me/ai-connections/:id'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const i = db.aiConnections.findIndex((c) => c.id === params.id)
    const current = db.aiConnections[i]
    if (!current) return apiError('not_found')
    const conflict = guardVersion(request, current, true)
    if (conflict) return conflict
    const patch = patchOf(await readBody(request))
    if (!patch)
      return apiError('invalid_request', { fields: ['book_ids', 'access', 'can_create_books', 'hold_changes'] })
    // 0.7.0: only a connection that may write may open books; read-only must turn it off in the same patch.
    if ((patch.access ?? current.access) === 'read' && (patch.can_create_books ?? current.can_create_books))
      return apiError('invalid_request', { fields: ['can_create_books'] })
    const next: AiConnection = {
      ...current,
      ...patch,
      version: current.version + 1,
      updated_at: new Date().toISOString(),
    }
    db.aiConnections[i] = next
    return HttpResponse.json(next)
  }),

  http.delete(api('/me/ai-connections/:id'), async ({ params, request }) => {
    await latency()
    const blocked = guardWrite(request)
    if (blocked) return blocked
    const current = db.aiConnections.find((c) => c.id === params.id)
    if (!current) return apiError('not_found')
    const conflict = guardVersion(request, current, true)
    if (conflict) return conflict
    db.aiConnections = db.aiConnections.filter((c) => c.id !== current.id)
    return new HttpResponse(null, { status: 204 })
  }),
]
