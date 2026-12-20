import { describe, expect, it } from 'vitest'
import { getAllPages, request } from '@/api/client'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

/** The mock lists page like the backend (openapi `Limit`): 20 by default, 1–100, a 400 otherwise. */
describe('mock list paging', () => {
  const path = `/books/${SAMPLE.bookId}/bookings`
  const many = () => {
    const first = db.bookings[0]
    if (!first) throw new Error('no booking')
    for (let i = 0; i < 45; i++) db.bookings.push({ ...first, id: `extra-${i}`, title: `示例预订 ${i}` })
  }

  it('serves 20 by default with a cursor, and refuses a limit over 100 or a cursor it never gave', async () => {
    many()
    const first = await request<{ items: unknown[]; next_cursor: string | null }>(path)
    expect(first.data.items).toHaveLength(20)
    expect(first.data.next_cursor).not.toBeNull()
    await expect(request(path, { query: { limit: 101 } })).rejects.toMatchObject({ code: 'invalid_request' })
    await expect(request(path, { query: { limit: 0 } })).rejects.toMatchObject({ code: 'invalid_request' })
    await expect(request(path, { query: { cursor: 'nope' } })).rejects.toMatchObject({ code: 'invalid_request' })
  })

  it('getAllPages follows next_cursor to the end, 100 at a time', async () => {
    many()
    const all = await getAllPages<{ id: string }>(path)
    expect(all.items).toHaveLength(db.bookings.filter((b) => b.book_id === SAMPLE.bookId).length)
    expect(all.next_cursor).toBeNull()
  })
})
