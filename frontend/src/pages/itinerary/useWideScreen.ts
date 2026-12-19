import { useSyncExternalStore } from 'react'

/** ui.md §2: the itinerary splits into two columns from 1024px. */
const QUERY = '(min-width: 1024px)'

function mql(): MediaQueryList | null {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function' ? window.matchMedia(QUERY) : null
}

function subscribe(onChange: () => void): () => void {
  const m = mql()
  m?.addEventListener('change', onChange)
  return () => m?.removeEventListener('change', onChange)
}

export function useWideScreen(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => mql()?.matches ?? false,
    () => false,
  )
}
