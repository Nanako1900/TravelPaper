import { describe, expect, it } from 'vitest'
import type { Booking, Item, ItemTime, Leg } from '@/api/types'
import { legTo, nowAndNext, stayBooking, todaysBookings } from './dayPosition'

const item = (id: string, time: ItemTime): Item => ({ id, time }) as Item
const exact = (start: string): ItemTime => ({ kind: 'exact', start })

const day = [
  item('a', exact('09:00')),
  item('b', { kind: 'range', start: '10:00', end: '12:00' }),
  item('c', { kind: 'period', label: '下午' }),
  item('d', exact('15:00')),
]

describe('nowAndNext', () => {
  it('finds the item under way and the next one', () => {
    expect(nowAndNext(day, '08:00')).toEqual({ currentId: null, nextId: 'a' })
    expect(nowAndNext(day, '09:30')).toEqual({ currentId: 'a', nextId: 'b' })
    expect(nowAndNext(day, '11:00')).toEqual({ currentId: 'b', nextId: 'd' })
    expect(nowAndNext(day, '15:00')).toEqual({ currentId: 'd', nextId: null })
  })

  it('treats a range that has ended as over', () => {
    expect(nowAndNext(day, '13:00')).toEqual({ currentId: null, nextId: 'd' })
  })
})

describe('legTo', () => {
  const legs = [
    { id: 'l1', from_item_id: null, to_item_id: 'a' },
    { id: 'l2', from_item_id: 'a', to_item_id: 'b' },
  ] as Leg[]
  it('takes the leg that ends at the item, from the stay for the first one', () => {
    expect(legTo(legs, day, 'b')?.id).toBe('l2')
    expect(legTo(legs, day, 'a')?.id).toBe('l1')
    expect(legTo(legs, day, 'd')).toBeNull()
  })
})

describe('todaysBookings', () => {
  const b = (id: string, item_id: string | null, status: Booking['status'] = 'booked') =>
    ({ id, item_id, status }) as Booking
  const list = [b('x', 'd'), b('y', 'a'), b('stay', 'b'), b('gone', 'c', 'dropped'), b('free', null)]
  it("keeps today's items' bookings in day order, without the stay or dropped ones", () => {
    expect(todaysBookings(list, day, 'b').map((x) => x.id)).toEqual(['y', 'x'])
    expect(stayBooking(list, 'b')?.id).toBe('stay')
    expect(stayBooking(list, null)).toBeNull()
  })
})
