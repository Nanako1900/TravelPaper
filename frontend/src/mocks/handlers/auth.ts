import { HttpResponse, http } from 'msw'
import type { Attention } from '@/api/types'
import { db } from '../db'
import { SAMPLE } from '../fixtures/sampleTrip'
import { api, apiError, auth, guardSession, guardWrite, latency, readBody } from '../http'
import { scenario } from '../scenario'
import { routes } from '@/app/paths'

export const authHandlers = [
  http.get(api('/me'), async () => {
    await latency()
    return guardSession() ?? HttpResponse.json(db.user)
  }),

  http.get(api('/me/attention'), async () => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const items: Attention[] = [
      {
        kind: 'booking_due',
        book_id: SAMPLE.bookId,
        title: '雾川到星原的特急',
        target: routes.bookings(SAMPLE.bookId),
      },
    ]
    return HttpResponse.json({ items, next_cursor: null })
  }),

  // Dev login: no session yet, so no CSRF token to check.
  http.post(auth('/dev-login'), async ({ request }) => {
    const body = await readBody(request)
    const name = typeof body.name === 'string' ? body.name.trim() : ''
    if (!name || name.length > 20) return apiError('invalid_request', { fields: ['name'] })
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
