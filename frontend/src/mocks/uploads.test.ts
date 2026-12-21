/** The multipart shapes of POST /attachments and POST /photos, as the mock checks them (openapi 0.6.0). */
import { describe, expect, it } from 'vitest'
import type { Attachment } from '@/api/types'
import { db, daySummary } from './db'
import { SAMPLE } from './fixtures/sampleTrip'
import { tripDay } from '@/test/sampleData'

const base = `http://localhost/api/v1/books/${SAMPLE.bookId}`
const PNG = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10, 1, 2, 3])

/** Node's own FormData and Blob (jsdom's cannot be sent by Node's fetch). */
async function nodeForm() {
  const F = (await new Response('', { headers: { 'content-type': 'application/x-www-form-urlencoded' } }).formData())
    .constructor as typeof FormData
  const B = (await new Response('').blob()).constructor as typeof Blob
  return { form: new F(), json: (v: unknown) => new B([JSON.stringify(v)], { type: 'application/json' }), B }
}

type Part = [name: string, value: unknown, kind?: 'json' | 'text']

async function post(path: string, parts: Part[], headers: Record<string, string> = {}) {
  const { form, json, B } = await nodeForm()
  for (const [name, value, kind] of parts) form.append(name, kind === 'text' ? String(value) : json(value))
  form.append('file', new B([PNG], { type: 'image/png' }), 'a.png')
  return fetch(`${base}${path}`, { method: 'POST', body: form, headers: { 'X-TP-CSRF': SAMPLE.csrfToken, ...headers } })
}

const own = { origin: 'own' }
const web = { origin: 'external', source_name: '示例站', source_url: 'https://example.org/p' }

describe('mock uploads follow the multipart contract', () => {
  it('takes the target as one JSON part; flat target fields are refused', async () => {
    const flat = await post('/attachments', [
      ['target_type', 'booking', 'text'],
      ['target_id', SAMPLE.bookings.hotelA, 'text'],
    ])
    expect(flat.status).toBe(400)
    const res = await post('/attachments', [
      ['target', { type: 'booking', id: SAMPLE.bookings.hotelA }],
      ['taken_at', '2027-01-01T08:00:00Z', 'text'],
    ])
    expect(res.status).toBe(201)
    const a = (await res.json()) as Attachment
    expect(a).toMatchObject({ role: 'voucher', target: { type: 'booking', id: SAMPLE.bookings.hotelA } })
    expect(db.bookings.find((b) => b.id === SAMPLE.bookings.hotelA)?.attachment_ids).toContain(a.id)
    const text = await post('/attachments', [['target', JSON.stringify({ type: 'item', id: 'x' }), 'text']])
    expect(text.status).toBe(400)
  })

  it('without a target the file goes to my 待整理', async () => {
    const res = await post('/attachments', [])
    expect(((await res.json()) as Attachment).role).toBe('inbox')
  })

  it('adds a 配图 from two JSON parts, never with If-Match, and never replaces', async () => {
    const target = { type: 'day', id: tripDay(0) }
    const before = daySummary(SAMPLE.bookId, tripDay(0))
    const withIfMatch = await post(
      '/photos',
      [
        ['target', target],
        ['photo', web],
      ],
      { 'If-Match': '"0"' },
    )
    expect(withIfMatch.status).toBe(400)
    const res = await post('/photos', [
      ['target', target],
      ['photo', web],
    ])
    expect(res.status).toBe(201)
    const added = (await res.json()) as Attachment
    const after = daySummary(SAMPLE.bookId, tripDay(0))
    expect(after.photo_ids).toEqual([...(before.photo_ids ?? []), added.id])
    expect(after.photo_id).toBe(before.photo_id)
  })

  it('needs a source for a picture from elsewhere; our own needs only its origin and is credited to me', async () => {
    const target = { type: 'book', id: SAMPLE.bookId }
    const mine = await post('/photos', [
      ['target', target],
      ['photo', own],
    ])
    expect(mine.status).toBe(201)
    expect(((await mine.json()) as Attachment).photo).toEqual({ origin: 'own', source_name: '阿树', source_url: null })
    const { source_url: _url, ...noUrl } = web
    void _url
    const missing = await post('/photos', [
      ['target', target],
      ['photo', noUrl],
    ])
    expect(missing.status).toBe(400)
    expect(await missing.json()).toMatchObject({ error: { details: { fields: ['photo'] } } })
    const http = await post('/photos', [
      ['target', target],
      ['photo', { ...web, source_url: 'http://example.org' }],
    ])
    expect(http.status).toBe(400)
    const noName = await post('/photos', [
      ['target', target],
      ['photo', { ...web, source_name: null }],
    ])
    expect(noName.status).toBe(400)
    const oldCredit = await post('/photos', [
      ['target', target],
      ['photo', { ...web, author: '示例站', license: 'CC BY 4.0' }],
    ])
    expect(oldCredit.status).toBe(400)
  })

  it('keeps at most 6 pictures on a target, and no AI picture on a stay', async () => {
    const target = { type: 'book', id: SAMPLE.bookId }
    for (let i = 0; i < 6; i++)
      expect(
        (
          await post('/photos', [
            ['target', target],
            ['photo', own],
          ])
        ).status,
      ).toBe(201)
    const seventh = await post('/photos', [
      ['target', target],
      ['photo', own],
    ])
    expect(seventh.status).toBe(422)
    expect(await seventh.json()).toMatchObject({ error: { details: { rule: 'photo_limit' } } })
    const stay = db.items.find((i) => i.type === 'stay')
    const ai = { ...web, origin: 'ai_generated' }
    const res = await post('/photos', [
      ['target', { type: 'item', id: stay?.id }],
      ['photo', ai],
    ])
    expect(res.status).toBe(422)
    expect(await res.json()).toMatchObject({ error: { details: { rule: 'photo_origin_restricted' } } })
  })
})
