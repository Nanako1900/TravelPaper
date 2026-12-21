import { describe, expect, it } from 'vitest'
import {
  MAX_WAYPOINTS,
  dayRouteUrl,
  directionsUrl,
  isCompleteMapsUrl,
  isGoogleMapsUrl,
  legUrl,
  navigateUrl,
  placeQuery,
  safeHttpUrl,
  searchUrl,
} from './maps'

function must(url: string | null): string {
  if (url === null) throw new Error('expected a URL')
  return url
}
const params = (url: string | null) => new URL(must(url)).searchParams

describe('placeQuery', () => {
  it('joins name and address, trimming both', () => {
    expect(placeQuery({ name: ' 河畔旅舍 ', address: ' 雾川 1-2 ' })).toBe('河畔旅舍 雾川 1-2')
    expect(placeQuery({ name: '雾川老街', address: null })).toBe('雾川老街')
  })
})

describe('searchUrl', () => {
  it('uses the documented search scheme', () => {
    expect(searchUrl('雾川老街')).toBe(
      'https://www.google.com/maps/search/?api=1&query=%E9%9B%BE%E5%B7%9D%E8%80%81%E8%A1%97',
    )
  })

  it('encodes characters that would otherwise break the URL', () => {
    const awkward = 'A&B #2 / C?x=1|y + 50% "q"\nnext'
    const url = must(searchUrl(awkward))
    expect(url).not.toMatch(/[ #|"\n]/)
    expect(url.split('&')).toHaveLength(2) // api=1, query=… — no injected parameters
    expect(params(url).get('query')).toBe(awkward)
    expect(params(url).get('x')).toBeNull()
  })
})

describe('directionsUrl', () => {
  it('builds directions with transit and no origin (current location)', () => {
    const url = must(navigateUrl({ name: '星原展望台', address: null }))
    expect(url.startsWith('https://www.google.com/maps/dir/?api=1&destination=')).toBe(true)
    expect(params(url).get('destination')).toBe('星原展望台')
    expect(params(url).get('travelmode')).toBe('transit')
    expect(params(url).has('origin')).toBe(false)
  })

  it('encodes waypoints and their | separator', () => {
    const url = must(directionsUrl({ origin: 'A', destination: 'D', waypoints: ['B|1', 'C & co'] }))
    expect(url).toContain('waypoints=B%7C1%7CC%20%26%20co')
    expect(params(url).get('waypoints')).toBe('B|1|C & co')
    expect(params(url).has('travelmode')).toBe(false)
  })

  it('caps waypoints at the documented maximum', () => {
    const many = Array.from({ length: 15 }, (_, i) => `P${i}`)
    const url = directionsUrl({ origin: 'S', destination: 'E', waypoints: many })
    expect(params(url).get('waypoints')?.split('|')).toHaveLength(MAX_WAYPOINTS)
  })
})

describe('dayRouteUrl', () => {
  it('puts the places in order without a travel mode', () => {
    const url = dayRouteUrl([
      { name: '河畔旅舍', address: null },
      { name: '雾川老街', address: null },
      { name: '河边食堂', address: '雾川 3-4' },
    ])
    expect(url).not.toBeNull()
    const p = params(url ?? '')
    expect(p.get('origin')).toBe('河畔旅舍')
    expect(p.get('waypoints')).toBe('雾川老街')
    expect(p.get('destination')).toBe('河边食堂 雾川 3-4')
    expect(p.has('travelmode')).toBe(false)
  })

  it('needs at least two places', () => {
    expect(dayRouteUrl([{ name: 'X', address: null }])).toBeNull()
    expect(dayRouteUrl([])).toBeNull()
  })
})

describe('legUrl', () => {
  it('maps leg modes to Google travel modes', () => {
    const a = { name: 'A', address: null }
    const b = { name: 'B', address: null }
    expect(params(legUrl(a, b, 'walk')).get('travelmode')).toBe('walking')
    expect(params(legUrl(a, b, 'taxi')).get('travelmode')).toBe('driving')
    expect(params(legUrl(a, b, 'high_speed_rail')).get('travelmode')).toBe('transit')
    expect(params(legUrl(a, b, 'bus')).get('origin')).toBe('A')
  })
})

describe('safeHttpUrl', () => {
  it('allows only http and https', () => {
    expect(safeHttpUrl('https://maps.app.goo.gl/abc')).toBe('https://maps.app.goo.gl/abc')
    expect(safeHttpUrl('javascript:alert(1)')).toBeNull()
    expect(safeHttpUrl('data:text/html,hi')).toBeNull()
    expect(safeHttpUrl('not a url')).toBeNull()
    expect(safeHttpUrl(null)).toBeNull()
  })
})

describe('isGoogleMapsUrl', () => {
  it.each([
    'https://www.google.com/maps/place/Somewhere',
    'https://www.google.co.jp/maps/search/?api=1&query=x',
    'https://maps.google.com/?q=x',
    'https://maps.app.goo.gl/AbCdEf123',
    'https://goo.gl/maps/AbC',
  ])('accepts %s', (url) => expect(isGoogleMapsUrl(url)).toBe(true))

  it.each([
    'https://evil.example/maps',
    'https://google.com.evil.example/maps',
    'https://www.google.com/search?q=maps',
    'javascript:alert(1)//google.com/maps',
    'ftp://maps.google.com/',
    'https://goo.gl/xyz',
  ])('rejects %s', (url) => expect(isGoogleMapsUrl(url)).toBe(false))
})

describe('missing parts give no link', () => {
  it('returns null without a destination, query or leg origin', () => {
    expect(searchUrl('  ')).toBeNull()
    expect(directionsUrl({ destination: ' ' })).toBeNull()
    expect(navigateUrl({ name: '', address: null })).toBeNull()
    expect(legUrl({ name: '', address: null }, { name: 'B', address: null }, 'walk')).toBeNull()
    expect(legUrl({ name: 'A', address: null }, { name: ' ', address: '' }, 'walk')).toBeNull()
    expect(
      dayRouteUrl([
        { name: '', address: null },
        { name: 'B', address: null },
      ]),
    ).toBeNull()
  })
})

describe('isCompleteMapsUrl', () => {
  it('rejects scheme links without their required parts', () => {
    expect(isCompleteMapsUrl('https://www.google.com/maps/dir/?api=1&travelmode=transit')).toBe(false)
    expect(isCompleteMapsUrl('https://www.google.com/maps/search/?api=1&query=')).toBe(false)
    expect(isCompleteMapsUrl('https://www.google.com/maps/dir/?api=1&destination=B', true)).toBe(false)
    expect(isCompleteMapsUrl('javascript:alert(1)')).toBe(false)
    expect(isCompleteMapsUrl(null)).toBe(false)
  })
  it('accepts complete scheme links and opaque share links', () => {
    expect(isCompleteMapsUrl('https://www.google.com/maps/dir/?api=1&destination=B')).toBe(true)
    expect(isCompleteMapsUrl('https://www.google.com/maps/dir/?api=1&origin=A&destination=B', true)).toBe(true)
    expect(isCompleteMapsUrl('https://www.google.com/maps/search/?api=1&query=x')).toBe(true)
    expect(isCompleteMapsUrl('https://maps.app.goo.gl/AbC', true)).toBe(true)
  })
})
