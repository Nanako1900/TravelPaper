import { describe, expect, it } from 'vitest'
import { db } from '@/mocks/db'
import { sortBetween } from '@/mocks/handlers/itinerary'
import { diffItem, itemSchema, toFormValues, toItemFields } from './itemForm'
import { neighbourTarget } from './moves'
import { dbItem } from '@/test/sampleData'

const ids = ['m1', 'm2', 'm3']

describe('item form mapping', () => {
  it('round-trips an item without changes', () => {
    const item = dbItem('河边晚饭')
    const fields = toItemFields(toFormValues(item, ids), ids)
    expect(diffItem(item, fields)).toEqual({})
  })

  it('compares by value, not by the key order the server used', () => {
    const item = dbItem('河边晚饭')
    const fields = toItemFields(toFormValues(item, ids), ids)
    const reordered = item.place
      ? { ...item, place: { maps_url: item.place.maps_url, address: item.place.address, name: item.place.name } }
      : item
    expect(diffItem(reordered, fields)).toEqual({})
  })

  it('clears transport or stay details that no longer match a new type', () => {
    const train = db.items.find((i) => i.transport)
    if (!train) throw new Error('no train in the sample')
    const fields = toItemFields({ ...toFormValues(train, ids), type: 'sight' }, ids)
    expect(diffItem(train, fields)).toMatchObject({ type: 'sight', transport: null })
    expect(diffItem(train, fields)).not.toHaveProperty('stay')
  })

  it('maps "everyone ticked" to [] and a subset to ids in member order', () => {
    const v = toFormValues(null, ids)
    expect(toItemFields(v, ids).participant_ids).toEqual([])
    expect(toItemFields({ ...v, participants: ['m3', 'm1'] }, ids).participant_ids).toEqual(['m1', 'm3'])
  })

  it('builds each time kind and clears an empty place', () => {
    const v = { ...toFormValues(null, ids), title: 'x' }
    expect(toItemFields({ ...v, timeKind: 'range', start: '09:00', end: '10:30' }, ids).time).toEqual({
      kind: 'range',
      start: '09:00',
      end: '10:30',
    })
    expect(toItemFields({ ...v, timeKind: 'period', label: '晚上' }, ids).time).toEqual({
      kind: 'period',
      label: '晚上',
    })
    expect(toItemFields(v, ids).place).toBeNull()
  })

  it('sends only changed fields', () => {
    const item = dbItem('老街散步')
    const v = toFormValues(item, ids)
    expect(Object.keys(diffItem(item, toItemFields({ ...v, note: '傍晚去' }, ids)))).toEqual(['note'])
  })

  it('leaves what someone else changed since the form was filled', () => {
    const item = dbItem('老街散步')
    const was = toItemFields(toFormValues(item, ids), ids)
    const on = { ...item, note: '走东口', place: { name: '老街东口', address: '老街 3', maps_url: null } }
    const mine = (v: Partial<ReturnType<typeof toFormValues>>) =>
      diffItem(on, toItemFields({ ...toFormValues(item, ids), ...v }, ids), was)
    expect(mine({})).toEqual({})
    expect(mine({ placeName: '老街入口' })).toEqual({ place: { name: '老街入口', address: '老街 3', maps_url: null } })
    // Taking the whole place out is my change, whatever they did to its parts.
    expect(mine({ placeName: '' })).toEqual({ place: null })
  })

  it('does not count someone joining the trip while the form is open as a change of who goes', () => {
    const item = { ...dbItem('老街散步'), participant_ids: [] }
    const values = toFormValues(item, ids)
    const now = [...ids, 'm4']
    expect(diffItem(item, toItemFields(values, now), toItemFields(values, now))).toEqual({})
  })

  it('reports every problem at once', () => {
    const r = itemSchema.safeParse({ ...toFormValues(null, ids), timeKind: 'exact', participants: [] })
    expect(r.success).toBe(false)
    const paths = r.error?.issues.map((i) => i.path[0])
    expect(paths).toEqual(expect.arrayContaining(['title', 'start', 'participants']))
  })
})

describe('neighbourTarget', () => {
  const day = db.items.filter((i) => i.date === dbItem('到雾川站').date)
  it('moves up after the item two above, or to the top', () => {
    expect(neighbourTarget(day[0]!, day, 'up')).toBeNull()
    expect(neighbourTarget(day[1]!, day, 'up')?.after_item_id).toBeNull()
    expect(neighbourTarget(day[2]!, day, 'up')?.after_item_id).toBe(day[0]!.id)
  })
  it('moves down after the next item', () => {
    expect(neighbourTarget(day[0]!, day, 'down')?.after_item_id).toBe(day[1]!.id)
    expect(neighbourTarget(day.at(-1)!, day, 'down')).toBeNull()
  })
})

describe('mock sortBetween', () => {
  it('always lands strictly between its neighbours', () => {
    const cases: [string, string | null][] = [
      ['', 'a001'],
      ['a001', 'a002'],
      ['a001', 'a0011'],
      ['a003', null],
      ['z1', 'z2'],
    ]
    for (const [a, b] of cases) {
      const s = sortBetween(a, b)
      expect(s > a).toBe(true)
      if (b !== null) expect(s < b).toBe(true)
    }
  })
})

describe('mock PATCH /items type and details', () => {
  it('refuses a type its details do not fit, and takes it with the details cleared', async () => {
    const { request } = await import('@/api/client')
    const train = db.items.find((i) => i.transport)
    if (!train) throw new Error('no train in the sample')
    const path = `/books/${train.book_id}/items/${train.id}`
    await expect(
      request(path, { method: 'PATCH', body: { type: 'sight' }, ifMatch: train.version }),
    ).rejects.toMatchObject({ code: 'rule_violation', details: { rule: 'item_type_details_mismatch' } })
    const ok = await request<{ type: string; transport: unknown }>(path, {
      method: 'PATCH',
      body: { type: 'sight', transport: null },
      ifMatch: train.version,
    })
    expect(ok.data).toMatchObject({ type: 'sight', transport: null })
  })
})
