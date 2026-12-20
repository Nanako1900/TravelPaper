import type { DataRouter, Location, RouterState, RouterSubscriber } from 'react-router'
import { transitionKind } from './pagePlaces'

/**
 * Draws each committed navigation inside `document.startViewTransition`
 * (README "Moving between pages"), with `html[data-nav]` telling the CSS which
 * way to move (pagePlaces.ts decides). Browsers without view transitions, and
 * "reduce motion", switch at once. So does a back swipe from the screen edge,
 * which iOS already animates itself. Loaded after the first screen; router.ts
 * routes updates through it once it is here.
 */

type UpdateOpts = Parameters<RouterSubscriber>[1]

interface ViewTransitionLike {
  finished: Promise<unknown>
  ready: Promise<unknown>
  updateCallbackDone: Promise<unknown>
  skipTransition(): void
}
type StartViewTransition = (update: () => void) => ViewTransitionLike

/** A back swipe from the screen edge: iOS plays its own animation for it. */
const EDGE = 24
const EDGE_GRACE_MS = 800

function historyIndex(): number | null {
  const idx = (window.history.state as { idx?: unknown } | null)?.idx
  return typeof idx === 'number' ? idx : null
}

export type TransitionDriver = (fn: RouterSubscriber, ...args: Parameters<RouterSubscriber>) => void

/** null where the browser has no view transitions. */
export function createTransitionDriver(router: DataRouter): TransitionDriver | null {
  const doc = document as Document & { startViewTransition?: StartViewTransition }
  if (typeof doc.startViewTransition !== 'function') return null
  const start = doc.startViewTransition.bind(doc)
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  // The itinerary's two columns (pages/itinerary/useWideScreen.ts): an item opens beside its day.
  const wide = window.matchMedia?.('(min-width: 1024px)')

  let edgeTouch: { active: boolean; at: number } = { active: false, at: 0 }
  let uaAnimatedPop = false
  window.addEventListener(
    'touchstart',
    (e) => {
      const x = e.touches[0]?.clientX ?? EDGE + 1
      if (x <= EDGE || x >= window.innerWidth - EDGE) edgeTouch = { active: true, at: Date.now() }
    },
    { passive: true, capture: true },
  )
  const endTouch = () => {
    if (edgeTouch.active) edgeTouch = { active: false, at: Date.now() }
  }
  window.addEventListener('touchend', endTouch, { passive: true, capture: true })
  window.addEventListener('touchcancel', endTouch, { passive: true, capture: true })
  // Capture: runs before the router's own popstate listener.
  window.addEventListener(
    'popstate',
    (e) => {
      const ua = (e as PopStateEvent & { hasUAVisualTransition?: boolean }).hasUAVisualTransition
      const swiped = edgeTouch.active || Date.now() - edgeTouch.at < EDGE_GRACE_MS
      uaAnimatedPop = ua === true || swiped
    },
    { capture: true },
  )

  let shown: Location = router.state.location
  let shownIdx = historyIndex()
  let queued: { state: RouterState; opts: UpdateOpts } | null = null
  let running: ViewTransitionLike | null = null

  return (fn, state, opts) => {
    if (queued) {
      // A transition is about to draw: it draws this newer state instead.
      queued = { state, opts }
      return
    }
    const moved = state.navigation.state === 'idle' && state.location.key !== shown.key
    if (!moved) return fn(state, opts)
    const idx = historyIndex()
    const pop = state.historyAction === 'POP'
    const kind = transitionKind(
      shown.pathname,
      state.location.pathname,
      pop && idx !== null && shownIdx !== null ? idx < shownIdx : null,
      { wide: wide?.matches ?? false },
    )
    const skip = !kind || reduced?.matches || (pop && uaAnimatedPop)
    shown = state.location
    shownIdx = idx
    uaAnimatedPop = false
    if (skip) {
      running?.skipTransition()
      return fn(state, opts)
    }
    running?.skipTransition()
    queued = { state, opts }
    document.documentElement.dataset.nav = kind
    const t = start(() => {
      const next = queued
      queued = null
      if (next) fn(next.state, { ...next.opts, flushSync: true, viewTransitionOpts: undefined })
    })
    running = t
    t.ready.catch(() => undefined)
    t.updateCallbackDone.catch(() => undefined)
    void t.finished
      .catch(() => undefined)
      .finally(() => {
        if (running !== t) return
        running = null
        delete document.documentElement.dataset.nav
      })
  }
}
