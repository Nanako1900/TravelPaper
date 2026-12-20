/** How far the indicator moves for a finger that moved `dy` pixels down (it lags, then stops). */
export const PULL_MAX = 96
/** Let go past this and the data is fetched again. */
export const PULL_TRIGGER = 64

export function pullDistance(dy: number): number {
  if (dy <= 0) return 0
  return Math.min(PULL_MAX, Math.round(dy * 0.5))
}

/**
 * A pull may start only with the page at its very top, and not inside an open
 * sheet or viewer, a page locked behind one, or a box that scrolls on its own
 * and is not at its own top.
 */
export function canStartPull(target: EventTarget | null, scrollY: number): boolean {
  if (scrollY > 0) return false
  if (document.documentElement.style.overflow === 'hidden') return false
  let el = target instanceof Element ? target : null
  while (el && el !== document.body) {
    if (el.getAttribute('aria-modal') === 'true') return false
    if (el instanceof HTMLElement && el.scrollTop > 0) return false
    el = el.parentElement
  }
  return true
}
