import { describe, expect, it } from 'vitest'
import { request } from '@/api/client'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

describe('mock PUT /legs', () => {
  const existing = () => {
    const leg = db.legs[0]
    if (!leg) throw new Error('no leg')
    return leg
  }
  const body = () => {
    const l = existing()
    return { date: l.date, from_item_id: l.from_item_id, to_item_id: l.to_item_id, mode: 'walk', minutes: 9 }
  }
  const path = `/books/${SAMPLE.bookId}/legs`

  it('requires If-Match when the leg exists', async () => {
    await expect(request(path, { method: 'PUT', body: body() })).rejects.toMatchObject({ code: 'invalid_request' })
    await expect(request(path, { method: 'PUT', body: body(), ifMatch: 99 })).rejects.toMatchObject({
      code: 'version_conflict',
    })
    const ok = await request(path, { method: 'PUT', body: body(), ifMatch: existing().version })
    expect(ok.status).toBe(200)
    expect(db.changeSets[0]?.summary).toBeNull()
  })

  it('creates a new leg without If-Match', async () => {
    const l = existing()
    const res = await request(path, {
      method: 'PUT',
      body: { ...body(), from_item_id: l.to_item_id, to_item_id: null },
    })
    expect(res.status).toBe(201)
  })
})

describe('mock day revert', () => {
  it('answers with a RevertResult', async () => {
    const date = db.books[0]?.start_date ?? ''
    const patched = await request(`/books/${SAMPLE.bookId}/days/${date}`, {
      method: 'PATCH',
      body: { city: '雾川北' },
      ifMatch: 0,
    })
    const cs = patched.changeSetId ?? ''
    const res = await request<{ change_set: { id: string; summary: unknown } | null; results: unknown[] }>(
      `/books/${SAMPLE.bookId}/changes/${cs}/revert`,
      { method: 'POST', body: {} },
    )
    expect(res.data.results).toEqual([{ op_id: `${cs}-0`, outcome: 'reverted', reason: null }])
    expect(res.data.change_set?.id).toBe(res.changeSetId)
    expect(res.data.change_set?.summary).toBeNull()
  })
})
