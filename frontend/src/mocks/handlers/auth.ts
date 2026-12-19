import { HttpResponse, http } from 'msw'
import type { Attention } from '@/api/types'
import { db } from '../db'
import { SAMPLE } from '../fixtures/sampleTrip'
import { api, apiError, auth, guardSession, guardWrite, latency, readBody } from '../http'
import { scenario } from '../scenario'

export const authHandlers = [
  http.get(api('/me'), async () => {
    await latency()
    return guardSession() ?? HttpResponse.json(db.user)
  }),

  http.get(api('/me/attention'), async () => {
    await latency()
    const blocked = guardSession()
    if (blocked) return blocked
    const train = db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    const items: Attention[] = train
      ? [
          {
            kind: 'booking_due',
            target: { book_id: SAMPLE.bookId, type: 'booking', id: train.id },
            subject: train.title,
            date: train.due_date,
            actor_member_id: null,
          },
        ]
      : []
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
