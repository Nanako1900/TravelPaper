import { matchPath } from 'react-router'
import { patterns } from './paths'

/**
 * Where a page sits in the app, and so how moving to another one looks
 * (README "Moving between pages"): a page deeper in the app slides in from the
 * right (`forward`), going up or back slides the other way (`back`), and
 * switching between the four bottom tabs is a short cross-fade (`tab`).
 * The drawing is in pageTransitions.ts.
 */
export type TransitionKind = 'forward' | 'back' | 'tab'

/** The four bottom tabs' own pages, and 我的旅书. Their scroll position is kept per path. */
const TAB_ROOTS = [patterns.book, patterns.day, patterns.ledger, patterns.reader] as const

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

export function isTabRoot(pathname: string): boolean {
  const place = placeOf(pathname)
  return place.depth === 0 || place.tab !== undefined
}

/**
 * How to animate from one page to the next. `historyBack` is true when the
 * browser went back in its history (a back swipe or button), false when it
 * went forward, null for an in-app link (then depth decides).
 */
export function transitionKind(from: string, to: string, historyBack: boolean | null): TransitionKind | null {
  if (from === to) return null
  const a = placeOf(from)
  const b = placeOf(to)
  if (a.tab && b.tab && a.book === b.book) {
    // Another day of the itinerary is the same tab: the page itself handles that.
    return a.tab === b.tab ? null : 'tab'
  }
  if (historyBack !== null) return historyBack ? 'back' : 'forward'
  if (b.depth === a.depth) return 'forward'
  return b.depth > a.depth ? 'forward' : 'back'
}
