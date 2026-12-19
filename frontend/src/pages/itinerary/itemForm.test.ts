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
