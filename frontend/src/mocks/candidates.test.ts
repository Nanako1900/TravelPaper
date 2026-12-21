/** The mock follows openapi 0.10.0 for candidates, completeness and the public view of an undecided item. */
import { describe, expect, it } from 'vitest'
import type { Item } from '@/api/types'
import { db } from './db'
import { SAMPLE_CANDIDATES as C } from './fixtures/sampleCandidates'
import { SAMPLE_BOOK } from './fixtures/sampleBook'
import { SAMPLE } from './fixtures/sampleTrip'

const base = `http://localhost/api/v1/books/${SAMPLE.bookId}`
const item = (id: string) => db.items.find((i) => i.id === id) as Item
const send = (path: string, method: string, version: number | null, body?: unknown) =>
  fetch(`${base}${path}`, {
    method,
    headers: {
      'X-TP-CSRF': SAMPLE.csrfToken,
      'Content-Type': 'application/json',
      ...(version === null ? {} : { 'If-Match': `"${version}"` }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })

describe('candidates (mock)', () => {
  it('chooses with the item’s version, copies the option onto the item, and cancels back to the placeholder', async () => {
    const v = item(C.stayItem).version
    expect((await send(`/items/${C.stayItem}/choice`, 'PUT', v - 1, { candidate_id: C.cabin })).status).toBe(409)
    const res = await send(`/items/${C.stayItem}/choice`, 'PUT', v, { candidate_id: C.cabin })
    expect(res.status).toBe(200)
    const chosen = (await res.json()) as Item
    expect(chosen).toMatchObject({ title: '湖畔小木屋', undecided: false, chosen_candidate_id: C.cabin })
    expect(chosen.place?.address).toBe('星原湖北岸 3 号')
    expect(chosen.stay?.guests).toBe(3)
    // The option's 配图 become the item's.
    expect(chosen.photo_ids).toEqual([C.cabinPhoto])

    const back = (await (await send(`/items/${C.stayItem}/choice`, 'DELETE', chosen.version)).json()) as Item
    expect(back).toMatchObject({ title: '最后一晚住哪', undecided: true, chosen_candidate_id: null, place: null })
    expect(back.candidates).toHaveLength(3)
  })

  it('keeps 2–6 options, never removes the chosen one, and keeps bookings off an undecided item', async () => {
    const ramen = item(C.ramenItem)
    const remove = await send(`/items/${C.ramenItem}/candidates/${C.stationNoodles}`, 'DELETE', ramen.version)
    expect(await remove.json()).toMatchObject({ error: { details: { rule: 'candidate_limit' } } })
    const chosen = await send(`/items/${C.ramenItem}/candidates/${C.ramenStall}`, 'DELETE', ramen.version)
    expect(await chosen.json()).toMatchObject({ error: { details: { rule: 'candidate_selected' } } })
    const booking = await send('/bookings', 'POST', null, { title: '订最后一晚', item_id: C.stayItem })
    expect(await booking.json()).toMatchObject({ error: { details: { rule: 'item_undecided' } } })
  })

  it('reports what each day lacks, like check_book', async () => {
    const day = item(C.stayItem).date
    const res = await fetch(`${base}/completeness?date=${day}`)
    const body = (await res.json()) as { issue_count: number; days: { date: string; issues: { code: string }[] }[] }
    expect(body.days.map((d) => d.date)).toEqual([day])
    const codes = body.days[0]?.issues.map((i) => i.code) ?? []
    expect(codes).toContain('undecided_item')
    expect(codes).toContain('missing_candidate_photo')
    expect(body.issue_count).toBe(codes.length)
    expect((await fetch(`${base}/completeness?date=1999-01-01`)).status).toBe(404)
  })

  it('shows the public only the placeholder and that it is undecided, never the options', async () => {
    const share = db.shares.get(SAMPLE.bookId)
    if (share) share.include.stay_names = true
    const text = await (await fetch(`http://localhost/api/v1/public/books/${SAMPLE_BOOK.shareToken}`)).text()
    expect(text).toContain('"undecided":true')
    for (const secret of ['湖畔小木屋', '星光旅店', C.cabin, 'decide_by', 'candidates'])
      expect(text).not.toContain(secret)
  })
})
