import { describe, expect, it } from 'vitest'
import type { Item, Leg } from '@/api/types'
import { db } from '@/mocks/db'
import { dbItem } from '@/pages/itinerary/testUtils'
import { parseMinor } from './legForm'
import { buildRoute, gapMapsUrl } from './routeSequence'

describe('parseMinor', () => {
  it('turns decimals into exact minor units per currency', () => {
    expect(parseMinor('230', 'JPY')).toBe(230)
    expect(parseMinor('1,200', 'JPY')).toBe(1200)
    expect(parseMinor('12.50', 'CNY')).toBe(1250)
    expect(parseMinor('12.5', 'CNY')).toBe(1250)
    expect(parseMinor('0.07', 'CNY')).toBe(7)
  })
  it('rejects what it cannot represent exactly', () => {
    expect(parseMinor('12.5', 'JPY')).toBeNull()
    expect(parseMinor('1.005', 'CNY')).toBeNull()
    expect(parseMinor('-3', 'CNY')).toBeNull()
    expect(parseMinor('abc', 'CNY')).toBeNull()
    expect(parseMinor('', 'CNY')).toBeNull()
  })
})

describe('buildRoute', () => {
  const day = (title: string) => db.items.filter((i) => i.date === dbItem(title).date)

  it('pairs neighbours with their legs and adds stay ends only when there is a stay', () => {
    const items = day('到雾川站')
    const legs = db.legs.filter((l) => l.date === items[0]?.date)
    const r = buildRoute(items, legs, { morning: null, night: '河畔旅舍' })
    expect(r.start).toBeNull()
    expect(r.between).toHaveLength(items.length - 1)
    expect(r.between.every((g) => g.leg !== null)).toBe(true)
    expect(r.end).toMatchObject({ from: items.at(-1), to: null, leg: null })
  })

  it('is empty for an empty day', () => {
    expect(buildRoute([], [], { morning: 'x', night: 'y' })).toEqual({ start: null, between: [], end: null })
  })
})

describe('gapMapsUrl', () => {
  const a = { place: { name: 'A', address: null, maps_url: null } } as Item
  const b = { place: { name: 'B', address: null, maps_url: null } } as Item
  const leg = { mode: 'walk', maps_url: null } as Leg

  it("prefers the leg's own safe URL and ignores unsafe ones", () => {
    const own = { ...leg, maps_url: 'https://www.google.com/maps/dir/?api=1&origin=X&destination=Y' }
    expect(gapMapsUrl({ key: 'k', from: a, to: b, leg: own }, { morning: null, night: null })).toBe(own.maps_url)
    const bad = { ...leg, maps_url: 'javascript:alert(1)' }
    const url = gapMapsUrl({ key: 'k', from: a, to: b, leg: bad }, { morning: null, night: null })
    expect(new URL(url ?? '').searchParams.get('travelmode')).toBe('walking')
  })

  it('rebuilds an incomplete stored link, and gives none when an end has no place', () => {
    const empty = { ...leg, maps_url: 'https://www.google.com/maps/dir/?api=1&travelmode=transit' }
    const url = gapMapsUrl({ key: 'k', from: a, to: b, leg: empty }, { morning: null, night: null })
    expect(new URL(url ?? '').searchParams.get('origin')).toBe('A')
    const noPlace = { place: null } as Item
    expect(gapMapsUrl({ key: 'k', from: noPlace, to: b, leg: empty }, { morning: null, night: null })).toBeNull()
  })

  it('uses the stay for a null end, and gives up without a place', () => {
    const url = gapMapsUrl({ key: 'k', from: a, to: null, leg }, { morning: null, night: { name: 'H', address: null } })
    expect(new URL(url ?? '').searchParams.get('destination')).toBe('H')
    expect(gapMapsUrl({ key: 'k', from: a, to: null, leg }, { morning: null, night: null })).toBeNull()
  })
})
