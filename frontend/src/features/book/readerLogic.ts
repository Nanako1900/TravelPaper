/** Pure helpers for the reading view: what the cover, the overview and each day show. */
import type { ReaderBook, ReaderDay, ReaderItem, PublicLeg, PublicPage } from '@/api/book.types'
import { daysBetween } from '@/lib/time'

/** Nights between the first and the last day. */
export function nightsOf(book: Pick<ReaderBook, 'start_date' | 'end_date'>): number {
  return Math.max(0, daysBetween(book.start_date, book.end_date))
}

/** The cities in the order they are visited, each once per stretch: 雾川 → 星原. */
export function routeOf(days: Pick<ReaderDay, 'city'>[]): string[] {
  const out: string[] = []
  for (const d of days) if (d.city && out.at(-1) !== d.city) out.push(d.city)
  return out
}

export type NightStay = { date: string; kind: 'named'; title: string } | { date: string; kind: 'withheld' | 'none' }

/** Where we sleep each night (every day but the last). */
export function staysByNight(days: ReaderDay[]): NightStay[] {
  return days.slice(0, -1).map((d) => {
    if (d.stay_title) return { date: d.date, kind: 'named', title: d.stay_title }
    return { date: d.date, kind: d.stay_withheld ? 'withheld' : 'none' }
  })
}

export type DayEntry =
  { kind: 'item'; item: ReaderItem } | { kind: 'leg'; leg: PublicLeg; from: 'stay' | 'item'; to: 'stay' | 'item' }

/**
 * The day as it is read: items in order, with how we get from one to the
 * next between them, and the legs from and back to the stay at the ends.
 */
export function daySequence(day: Pick<ReaderDay, 'items' | 'legs'>): DayEntry[] {
  const leg = (from: string | null, to: string | null) =>
    day.legs.find((l) => l.from_item_id === from && l.to_item_id === to)
  const out: DayEntry[] = []
  const first = day.items[0]
  const last = day.items.at(-1)
  const start = first ? leg(null, first.id) : undefined
  if (start) out.push({ kind: 'leg', leg: start, from: 'stay', to: 'item' })
  day.items.forEach((item, i) => {
    out.push({ kind: 'item', item })
    const next = day.items[i + 1]
    const between = next ? leg(item.id, next.id) : undefined
    if (between) out.push({ kind: 'leg', leg: between, from: 'item', to: 'item' })
  })
  const end = last ? leg(last.id, null) : undefined
  if (end) out.push({ kind: 'leg', leg: end, from: 'item', to: 'stay' })
  return out
}

/** Pages pinned to a day go inside that day; the rest form the free-pages chapter. */
export function splitPages(
  pages: PublicPage[],
  dates: string[],
): { byDate: Map<string, PublicPage[]>; free: PublicPage[] } {
  const known = new Set(dates)
  const byDate = new Map<string, PublicPage[]>()
  const free: PublicPage[] = []
  for (const p of pages) {
    if (p.pinned_date && known.has(p.pinned_date)) byDate.set(p.pinned_date, [...(byDate.get(p.pinned_date) ?? []), p])
    else free.push(p)
  }
  return { byDate, free }
}

export const anchor = {
  overview: 'overview',
  day: (date: string) => `day-${date}`,
  pages: 'pages',
  page: (id: string) => `page-${id}`,
  spending: 'spending',
}

/** Is there anything to read at all? */
export function isEmptyBook(book: ReaderBook): boolean {
  return book.pages.length === 0 && book.days.every((d) => d.items.length === 0 && d.journals.length === 0)
}
