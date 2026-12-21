import type { AlbumDestination, AlbumFilter, AlbumPhoto } from '@/api/album.types'

export type AlbumView = 'day' | 'place'

/** What the URL says: `?date=` or `?item=&date=` or `?unsorted=1`, and `?by=place`. */
export interface AlbumScope {
  date: string | null
  itemId: string | null
  unsorted: boolean
  view: AlbumView
}

export function scopeOf(params: URLSearchParams): AlbumScope {
  const date = params.get('date')
  const itemId = params.get('item')
  const unsorted = params.get('unsorted') === '1' && !date && !itemId
  return {
    date: date && /^\d{4}-\d{2}-\d{2}$/.test(date) ? date : null,
    itemId: itemId || null,
    unsorted,
    view: params.get('by') === 'place' ? 'place' : 'day',
  }
}

/** The list filter: a 景点 alone (it decides the day), else a day, else 未归类, else everything. */
export function filterOf(scope: AlbumScope): AlbumFilter {
  if (scope.itemId) return { item_id: scope.itemId }
  if (scope.date) return { date: scope.date }
  if (scope.unsorted) return { unsorted: true }
  return {}
}

/** Where a photo picked here goes by default: here; on the whole album, by when it was taken. */
export function defaultDestination(scope: AlbumScope): AlbumDestination {
  if (scope.itemId) return { item_id: scope.itemId, date: scope.date }
  if (scope.date) return { date: scope.date }
  return {}
}

export interface PlaceGroup {
  /** null: on that day, not at any 景点. */
  itemId: string | null
  photos: AlbumPhoto[]
}

export interface DayGroup {
  /** null: 未归类. */
  date: string | null
  photos: AlbumPhoto[]
  places: PlaceGroup[]
}

/**
 * Photos in the server's order (day, then taken, then registered; no day
 * last) into days, and inside each day into 景点 in the day's own order
 * (`itemOrder`: item id → its place in the day; unknown ones after, then the
 * photos without a 景点).
 */
export function groupPhotos(photos: AlbumPhoto[], itemOrder: Map<string, number>): DayGroup[] {
  const days: DayGroup[] = []
  const byDate = new Map<string, DayGroup>()
  for (const p of photos) {
    const key = p.date ?? ''
    let g = byDate.get(key)
    if (!g) {
      g = { date: p.date, photos: [], places: [] }
      byDate.set(key, g)
      days.push(g)
    }
    g.photos.push(p)
  }
  // Anything without a day goes last, whatever order it arrived in.
  days.sort((a, b) => (a.date === null ? 1 : 0) - (b.date === null ? 1 : 0))
  for (const g of days) g.places = groupPlaces(g.photos, itemOrder)
  return days
}

function groupPlaces(photos: AlbumPhoto[], itemOrder: Map<string, number>): PlaceGroup[] {
  const places = new Map<string | null, PlaceGroup>()
  for (const p of photos) {
    const g = places.get(p.item_id) ?? { itemId: p.item_id, photos: [] }
    g.photos.push(p)
    places.set(p.item_id, g)
  }
  const rank = (id: string | null) => (id === null ? Infinity : (itemOrder.get(id) ?? Number.MAX_SAFE_INTEGER))
  return [...places.values()].sort((a, b) => rank(a.itemId) - rank(b.itemId))
}

/** "HEIC", "DNG", "JPG": the file's own extension, for a tile without a preview. */
export function fileKind(name: string): string {
  const m = /\.([A-Za-z0-9]{1,6})$/.exec(name)
  return m ? m[1]!.toUpperCase() : '?'
}

/** The 1-based day number in the trip, or null outside it. */
export function dayNumber(dates: string[], date: string): number | null {
  const i = dates.indexOf(date)
  return i < 0 ? null : i + 1
}

/** Who may delete: only the person who uploaded (design 谁能做什么). */
export function canDelete(photos: AlbumPhoto[], me: string): boolean {
  return photos.length > 0 && photos.every((p) => p.uploaded_by_member_id === me)
}

/** Where photos go: by when they were taken (upload only), 未归类 (move only), a day, or a 景点 on it. */
export type Place =
  | { kind: 'auto' }
  | { kind: 'unsorted' }
  | { kind: 'day'; date: string }
  | { kind: 'item'; date: string; itemId: string }

export function placeOfDestination(d: AlbumDestination): Place {
  if (d.item_id && d.date) return { kind: 'item', date: d.date, itemId: d.item_id }
  if (d.date) return { kind: 'day', date: d.date }
  return { kind: 'auto' }
}

/** As the API wants it: an item decides its day; 未归类 clears both. */
export function destinationOfPlace(p: Place): AlbumDestination {
  if (p.kind === 'item') return { item_id: p.itemId, date: p.date }
  if (p.kind === 'day') return { date: p.date }
  if (p.kind === 'unsorted') return { date: null, item_id: null }
  return {}
}
