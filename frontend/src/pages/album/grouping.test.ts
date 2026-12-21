import { describe, expect, it } from 'vitest'
import type { AlbumPhoto } from '@/api/album.types'
import { canDelete, defaultDestination, fileKind, filterOf, groupPhotos, scopeOf } from './grouping'

const p = (id: string, date: string | null, item: string | null, by = 'me') =>
  ({ id, date, item_id: item, uploaded_by_member_id: by }) as AlbumPhoto

describe('album scope', () => {
  it('reads the URL: a 景点 wins over its day, 未归类 only alone', () => {
    const s = scopeOf(new URLSearchParams('date=2099-01-02&item=i1&by=place'))
    expect(s).toEqual({ date: '2099-01-02', itemId: 'i1', unsorted: false, view: 'place' })
    expect(filterOf(s)).toEqual({ item_id: 'i1' })
    expect(defaultDestination(s)).toEqual({ item_id: 'i1', date: '2099-01-02' })
    expect(filterOf(scopeOf(new URLSearchParams('date=2099-01-03')))).toEqual({ date: '2099-01-03' })
    expect(filterOf(scopeOf(new URLSearchParams('unsorted=1')))).toEqual({ unsorted: true })
    expect(scopeOf(new URLSearchParams('unsorted=1&date=2099-01-03')).unsorted).toBe(false)
    expect(scopeOf(new URLSearchParams('date=nope')).date).toBeNull()
    expect(defaultDestination(scopeOf(new URLSearchParams()))).toEqual({})
  })
})

describe('groupPhotos', () => {
  it('groups by day in order, 未归类 last, and by 景点 in the day’s order, no 景点 last', () => {
    const photos = [
      p('1', '2099-01-01', 'b'),
      p('2', '2099-01-01', null),
      p('3', null, null),
      p('4', '2099-01-01', 'a'),
    ]
    const days = groupPhotos(
      photos,
      new Map([
        ['a', 0],
        ['b', 1],
      ]),
    )
    expect(days.map((d) => d.date)).toEqual(['2099-01-01', null])
    expect(days[0]!.places.map((g) => [g.itemId, g.photos.map((x) => x.id)])).toEqual([
      ['a', ['4']],
      ['b', ['1']],
      [null, ['2']],
    ])
    expect(days[1]!.photos.map((x) => x.id)).toEqual(['3'])
  })
})

describe('helpers', () => {
  it('names a file kind by its extension', () => {
    expect(fileKind('IMG_0001.dng')).toBe('DNG')
    expect(fileKind('no-extension')).toBe('?')
  })

  it('lets only the uploader delete', () => {
    expect(canDelete([p('1', null, null, 'me')], 'me')).toBe(true)
    expect(canDelete([p('1', null, null, 'me'), p('2', null, null, 'you')], 'me')).toBe(false)
    expect(canDelete([], 'me')).toBe(false)
  })
})
