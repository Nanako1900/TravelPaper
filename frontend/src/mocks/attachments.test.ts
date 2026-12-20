import { describe, expect, it } from 'vitest'
import type { Attachment } from '@/api/types'
import { db } from './db'
import { SAMPLE_ATTACHMENTS as A } from './fixtures/sampleAttachments'
import { SAMPLE } from './fixtures/sampleTrip'

const base = `http://localhost/api/v1/books/${SAMPLE.bookId}`
const get = (path: string) => fetch(`${base}${path}`)
const as = (member: string) => {
  const book = db.books[0]
  if (book) book.me = member
}

describe('attachment privacy in the mock backend', () => {
  it('an inbox is its owner’s alone, by list and by id', async () => {
    const mine = (await (await get('/inbox')).json()) as { items: Attachment[] }
    expect(mine.items.map((a) => a.id)).toEqual([A.inboxReceipt, A.inboxScreenshot])
    expect((await get(`/attachments/${A.heInbox}`)).status).toBe(404)
    expect((await get(`/attachments/${A.heInbox}/content`)).status).toBe(404)
    as(SAMPLE.members.he)
    const his = (await (await get('/inbox')).json()) as { items: Attachment[] }
    expect(his.items.map((a) => a.id)).toEqual([A.heInbox])
  })

  it('a personal expense’s receipt is only its owner’s', async () => {
    expect((await get(`/attachments/${A.coatReceipt}`)).status).toBe(200)
    as(SAMPLE.members.he)
    expect((await get(`/attachments/${A.coatReceipt}`)).status).toBe(404)
    expect((await get(`/attachments/${A.coatReceipt}/thumb`)).status).toBe(404)
  })

  it('pages the inbox like the server: 20 by default, 1–100, an opaque cursor', async () => {
    const first = (await (await get('/inbox?limit=1')).json()) as { items: Attachment[]; next_cursor: string | null }
    expect(first.items.map((a) => a.id)).toEqual([A.inboxReceipt])
    expect(first.next_cursor).not.toBeNull()
    const next = (await (await get(`/inbox?limit=1&cursor=${first.next_cursor}`)).json()) as {
      items: Attachment[]
      next_cursor: string | null
    }
    expect(next).toEqual({ items: [expect.objectContaining({ id: A.inboxScreenshot })], next_cursor: null })
    expect((await get('/inbox?limit=0')).status).toBe(400)
    expect((await get('/inbox?limit=101')).status).toBe(400)
    expect((await get('/inbox?cursor=nope')).status).toBe(400)
  })

  it('has no list of attachments by target: entities carry attachment_ids', () => {
    const coat = db.expenses.find((e) => e.split.mode === 'personal')
    expect(coat?.attachment_ids).toContain(A.coatReceipt)
    const hotel = db.bookings.find((b) => b.id === SAMPLE.bookings.hotelA)
    expect(hotel?.attachment_ids).toEqual([A.hotelVoucher])
    expect(db.bookings.some((b) => 'attachment_ids' in b && b.attachment_ids?.length === 0)).toBe(false)
  })

  it('serves the file only through the authenticated endpoint, with its type', async () => {
    const res = await get(`/attachments/${A.trainPdf}/content`)
    expect(res.headers.get('Content-Type')).toBe('application/pdf')
    expect((await res.text()).startsWith('%PDF')).toBe(true)
    const thumb = await get(`/attachments/${A.trainPdf}/thumb`)
    expect(thumb.headers.get('Content-Type')).toBe('image/png')
  })

  it('counts only my inbox in the overview', async () => {
    const res = (await (await fetch(`http://localhost/api/v1/books/${SAMPLE.bookId}`)).json()) as {
      counts: { inbox: number }
    }
    expect(res.counts.inbox).toBe(2)
  })
})
