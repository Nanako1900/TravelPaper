import { matchPath } from 'react-router'
import { patterns } from './paths'

/**
 * Where a page sits in the app, and so how moving to another one looks
 * (README "Moving between pages"): a page deeper in the app slides in from the
 * right (`forward`), going up or back slides the other way (`back`), and
 * switching between the four bottom tabs is a short cross-fade (`tab`).
 * Inside the itinerary, another day slides only the day's content, from the
 * right for a later day (`day-forward`) and from the left for an earlier one
 * (`day-back`); on a wide screen, opening an item only cross-fades the right
 * column (`panel`). The drawing is in pageTransitions.ts and styles/index.css.
 */
export type TransitionKind = 'forward' | 'back' | 'tab' | 'day-forward' | 'day-back' | 'panel'

/** The five bottom tabs' own pages, and 我的旅书. Their scroll position is kept per path. */
const TAB_ROOTS = [patterns.book, patterns.day, patterns.ledger, patterns.album, patterns.reader] as const

interface Place {
  /** 0: 我的旅书; 1: a tab of a book or a top-level page; 2+: a page inside those. */
  depth: number
  /** For a tab root: which tab and which book. */
  tab?: string
  book?: string
}

const DEPTH_1 = [patterns.newBook, patterns.join, patterns.connectAi, patterns.share]

export function placeOf(pathname: string): Place {
  const path = pathname.replace(/\/+$/, '') || '/'
  if (path === patterns.home) return { depth: 0 }
  for (const pattern of TAB_ROOTS) {
    const m = matchPath(pattern, path)
    if (m) return { depth: 1, tab: pattern, book: m.params.bookId }
  }
  if (DEPTH_1.some((p) => matchPath(p, path))) return { depth: 1 }
  return { depth: 2 }
}

/** A day of the itinerary or one of its items: which book, which day, which item. */
function itineraryPlace(path: string): { book: string; date: string; item: string | null } | null {
  const day = matchPath(patterns.day, path)
  if (day) return { book: day.params.bookId!, date: day.params.date!, item: null }
  const item = matchPath(patterns.item, path)
  if (item) return { book: item.params.bookId!, date: item.params.date!, item: item.params.itemId! }
  return null
}

/**
 * Between two places of one book's itinerary: another day slides the day's
 * content by date (also when going back in history: the dates still say which
 * way); on a wide screen, where the item sits beside its day, picking an item
 * of the same day only changes the right column. undefined: not decided here.
 */
function itineraryKind(from: string, to: string, wide: boolean): TransitionKind | null | undefined {
  const a = itineraryPlace(from)
  const b = itineraryPlace(to)
  if (!a || !b || a.book !== b.book) return undefined
  if (a.date !== b.date) {
    if (a.item === null && b.item === null) return b.date > a.date ? 'day-forward' : 'day-back'
    if (wide) return b.date > a.date ? 'day-forward' : 'day-back'
    return undefined
  }
  if (wide) return a.item === b.item ? null : 'panel'
  return undefined
}

export function isTabRoot(pathname: string): boolean {
  const place = placeOf(pathname)
  return place.depth === 0 || place.tab !== undefined
}

/**
 * How to animate from one page to the next. `historyBack` is true when the
 * browser went back in its history (a back swipe or button), false when it
 * went forward, null for an in-app link (then depth decides). `wide`: the
 * itinerary's two columns are on screen (≥ 1024px).
 */
export function transitionKind(
  from: string,
  to: string,
  historyBack: boolean | null,
  { wide = false }: { wide?: boolean } = {},
): TransitionKind | null {
  if (from === to) return null
  const inItinerary = itineraryKind(from, to, wide)
  if (inItinerary !== undefined) return inItinerary
  const a = placeOf(from)
  const b = placeOf(to)
  if (a.tab && b.tab && a.book === b.book) return a.tab === b.tab ? null : 'tab'
  if (historyBack !== null) return historyBack ? 'back' : 'forward'
  if (b.depth === a.depth) return 'forward'
  return b.depth > a.depth ? 'forward' : 'back'
}
