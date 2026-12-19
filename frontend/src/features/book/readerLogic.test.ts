import { describe, expect, it } from 'vitest'
import type { PublicDay, PublicItem, PublicLeg } from '@/api/book.types'
import { daySequence, nightsOf, routeOf, splitPages, staysByNight } from './readerLogic'

const item = (id: string): PublicItem => ({
  id,
  time: { kind: 'none' },
  type: 'sight',
  title: id,
  note: null,
  place: null,
  links: [],
  highlight: false,
  transport: null,
  stay: null,
  withheld: false,
  photo: null,
})
const leg = (from: string | null, to: string | null): PublicLeg => ({
  from_item_id: from,
  to_item_id: to,
  mode: 'walk',
  minutes: 5,
  note: null,
})
const day = (date: string, over: Partial<PublicDay> = {}): PublicDay => ({
  date,
  city: null,
  title: null,
  stay_title: null,
  stay_withheld: false,
  photo: null,
  items: [],
  legs: [],
  journals: [],
  ...over,
})

describe('readerLogic', () => {
  it('puts legs between items, and from / back to the stay at the ends', () => {
    const seq = daySequence({
      items: [item('a'), item('b')],
      legs: [leg('a', 'b'), leg(null, 'a'), leg('b', null), leg('x', 'y')],
    })
    expect(seq.map((e) => (e.kind === 'item' ? e.item.id : `${e.from}>${e.to}`))).toEqual([
      'stay>item',
      'a',
      'item>item',
      'b',
      'item>stay',
    ])
  })

  it('counts nights and lists cities once per stretch', () => {
    expect(nightsOf({ start_date: '2027-01-01', end_date: '2027-01-05' })).toBe(4)
    expect(routeOf([{ city: '雾川' }, { city: '雾川' }, { city: null }, { city: '星原' }])).toEqual(['雾川', '星原'])
  })

  it('says per night whether the stay is named, withheld or not set', () => {
    const nights = staysByNight([
      day('2027-01-01', { stay_title: '河畔旅舍' }),
      day('2027-01-02', { stay_withheld: true }),
      day('2027-01-03'),
      day('2027-01-04', { stay_title: '最后一天不算' }),
    ])
    expect(nights.map((n) => n.kind)).toEqual(['named', 'withheld', 'none'])
  })

  it('puts pinned pages in their day and the rest among the free pages', () => {
    const p = (id: string, pinned: string | null) => ({ id, title: id, body_md: '', pinned_date: pinned })
    const { byDate, free } = splitPages([p('a', null), p('b', '2027-01-02'), p('c', '2030-01-01')], ['2027-01-02'])
    expect(byDate.get('2027-01-02')?.map((x) => x.id)).toEqual(['b'])
    expect(free.map((x) => x.id)).toEqual(['a', 'c'])
  })
})
