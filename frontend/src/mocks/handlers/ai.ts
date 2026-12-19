import { HttpResponse, http } from 'msw'
import type { AiConnection } from '@/api/ai.types'
import { db } from '../db'
import { api, apiError, guardSession, guardVersion, guardWrite, latency, readBody } from '../http'

/** Validate a PATCH body (AiConnectionPatch); null when anything is off. */
function patchOf(body: Record<string, unknown>): Partial<AiConnection> | null {
  const patch: Partial<AiConnection> = {}
  const myBooks = new Set(db.books.map((b) => b.id))
  if ('book_ids' in body) {
    const ids = body.book_ids
    if (!Array.isArray(ids) || !ids.every((id) => typeof id === 'string' && myBooks.has(id))) return null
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
  http.get(api('/me/ai-connections'), async () => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const items = [...db.aiConnections].sort((a, b) => b.created_at.localeCompare(a.created_at))
    return HttpResponse.json({ items, next_cursor: null })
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
    const next: AiConnection = { ...current, ...patch, version: current.version + 1 }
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
