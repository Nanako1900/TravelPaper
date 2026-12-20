import { HttpResponse, http } from 'msw'
import { attentionFor } from '../attention'
import { db } from '../db'
import { api, apiError, auth, guardBook, guardSession, guardWrite, latency, paginate, readBody } from '../http'
import { scenario } from '../scenario'
import { nameProblem, trimName } from '@/lib/names'

/** openapi Id: a UUID. */
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export const authHandlers = [
  http.get(api('/me'), async () => {
    await latency()
    return guardSession() ?? HttpResponse.json(db.user)
  }),

  http.get(api('/me/attention'), async ({ request }) => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    // book_id (openapi AttentionBook): once, a valid id, else 400; a book I cannot see is 404.
    const ids = new URL(request.url).searchParams.getAll('book_id')
    if (ids.length > 1 || (ids.length === 1 && !UUID.test(ids[0] ?? '')))
      return apiError('invalid_request', { fields: ['book_id'] })
    const bookId = ids[0]
    if (bookId !== undefined) {
      const r = guardBook(bookId)
      if ('error' in r) return r.error
    }
    return paginate(request, attentionFor(bookId), (a) => `${a.kind}:${a.target.type}:${a.target.id}`)
  }),

  // Dev login: no session yet, so no CSRF token to check.
  http.post(auth('/dev-login'), async ({ request }) => {
    const body = await readBody(request)
    // openapi NameInput: trimmed 1–20 code points, no controls, U+200B or bidi controls (lib/names).
    if (typeof body.name !== 'string' || nameProblem(body.name))
      return apiError('invalid_request', { fields: ['name'] })
    const name = trimName(body.name)
    if (scenario() === 'logged-out') return apiError('unauthenticated')
    db.loggedIn = true
    db.user = { ...db.user, display_name: name }
    return new HttpResponse(null, { status: 204 })
  }),

  http.post(auth('/logout'), ({ request }) => {
    const blocked = guardWrite(request)
    if (blocked) return blocked
    db.loggedIn = false
    return new HttpResponse(null, { status: 204 })
  }),
]
