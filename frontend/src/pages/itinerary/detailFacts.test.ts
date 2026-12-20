import { describe, expect, it } from 'vitest'
import type { Booking, Item, Leg, Transport } from '@/api/types'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { dbItem } from '@/test/sampleData'
import {
  bookingFacts,
  bookingOf,
  expensePrefill,
  nextLeg,
  orderedPhotoIds,
  placeMapUrl,
  stayFacts,
  transportFacts,
  voucherIds,
} from './detailFacts'

const book = { local_currency: 'JPY', settle_currency: 'CNY' }
const labels = (facts: { label: string }[]) => facts.map((f) => f.label)

describe('item detail facts', () => {
  it('makes no stay or transport lines for an item without them', () => {
    expect(stayFacts(null)).toEqual([])
    expect(transportFacts(null, book)).toEqual([])
  })

  it('leaves out every missing transport field instead of saying 未填写', () => {
    const bare: Transport = {
      from: 'A',
      to: 'B',
      service: '巴士',
      number: null,
      depart_time: null,
      arrive_time: '09:05',
      seat_class: null,
      pax: 0,
      fare: null,
      booking_rule: null,
      reservation_no: '  ',
      seats: null,
      pickup: null,
    }
    expect(labels(transportFacts(bare, book))).toEqual(['班次', '到达'])
    const full = transportFacts(dbItem('雾川 → 星原 特急').transport, book)
    expect(labels(full)).toEqual(['班次', '出发', '到达', '座席', '人数', '票价'])
  })

  it('marks confirmation numbers as copyable and joins room and guests', () => {
    const stay = stayFacts(dbItem('入住河畔旅舍').stay)
    expect(stay.find((f) => f.label === '房型')?.value).toBe('三人间 · 3 人')
    expect(stay.find((f) => f.label === '确认号')).toMatchObject({ value: 'RS-2048', copyable: true })
    const other = stayFacts({ ...dbItem('入住星原山庄').stay!, room: null, guests: null })
    expect(labels(other)).toEqual(['入住', '退房'])
  })

  it('names who books it only while it is to do, and the due date only then', () => {
    const train = db.bookings.find((b) => b.id === SAMPLE.bookings.train) as Booking
    const todo = bookingFacts(train, SAMPLE.members.me, db.members, book)
    expect(todo.find((f) => f.label === '负责')?.value).toBe('你')
    expect(labels(todo)).toContain('截止')
    const done = bookingFacts({ ...train, status: 'booked' }, SAMPLE.members.me, db.members, book)
    expect(labels(done)).not.toContain('负责')
    expect(labels(done)).not.toContain('截止')
    const unclaimed = bookingFacts({ ...train, assignee_member_id: null }, SAMPLE.members.me, db.members, book)
    expect(unclaimed[0]?.value).toBe('还没人认领')
  })

  it('finds the booking by the item’s id or by the booking’s item', () => {
    const item = dbItem('入住河畔旅舍')
    expect(bookingOf(item, db.bookings)?.id).toBe(SAMPLE.bookings.hotelA)
    expect(bookingOf({ ...item, booking_id: null }, db.bookings)?.id).toBe(SAMPLE.bookings.hotelA)
    expect(bookingOf(dbItem('看星星'), db.bookings)).toBeUndefined()
  })

  it('names the next stop, that night’s stay for a leg that ends there, and nothing without a leg', () => {
    const a = { id: 'a' } as Item
    const b = { id: 'b', title: '下一站' } as Item
    const leg = (to: string | null) => ({ from_item_id: 'a', to_item_id: to }) as Leg
    expect(nextLeg(a, [a, b], [leg('b')])?.to).toBe('下一站')
    expect(nextLeg(a, [a, b], [leg(null)])?.to).toBe('回住处')
    expect(nextLeg(a, [a, b], [])).toBeNull()
    expect(nextLeg(a, [a], [leg('gone')])).toBeNull()
  })

  it('lists the booking’s vouchers first, without repeats', () => {
    const item = { attachment_ids: ['i1', 'b1'] } as unknown as Item
    expect(voucherIds(item, { attachment_ids: ['b1', 'b2'] } as Booking)).toEqual(['b1', 'b2', 'i1'])
    expect(voucherIds(item, undefined)).toEqual(['i1', 'b1'])
  })

  it('puts the main picture first', () => {
    expect(orderedPhotoIds({ photo_ids: ['p1', 'p2', 'p3'], cover_photo_id: 'p2' })).toEqual(['p2', 'p1', 'p3'])
    expect(orderedPhotoIds({ photo_ids: undefined, cover_photo_id: null })).toEqual([])
    expect(orderedPhotoIds({ photo_ids: ['p1'], cover_photo_id: 'gone' })).toEqual(['p1'])
  })

  it('opens only the place’s own, complete, http(s) map link — never one it builds', () => {
    const at = (maps_url: string | null) => ({ place: { name: '某处', address: null, maps_url } })
    expect(placeMapUrl(at('https://maps.app.goo.gl/abc'))).toBe('https://maps.app.goo.gl/abc')
    expect(placeMapUrl(at(null))).toBeNull()
    expect(placeMapUrl(at('javascript:alert(1)'))).toBeNull()
    expect(placeMapUrl(at('https://www.google.com/maps/search/?api=1'))).toBeNull()
    expect(placeMapUrl({ place: null })).toBeNull()
  })

  it('fills 记一笔 from the item', () => {
    const item = dbItem('手作工坊')
    expect(expensePrefill(item)).toEqual({
      description: '手作工坊',
      participants: item.participant_ids,
      category: 'shop',
      item_id: item.id,
      booking_id: item.booking_id,
    })
  })
})
