import { useSyncExternalStore } from 'react'

/**
 * Whether the server can be reached, as far as this page knows (README
 * "Offline"): the browser says it is offline, or the last request got no
 * answer at all. `navigator.onLine` alone is not enough on a phone: in a
 * subway or on hotel Wi-Fi it says "online" while nothing gets through.
 * Any answer from the server, even an error, clears the second case.
 */
let failing = false
const listeners = new Set<() => void>()
const notify = () => listeners.forEach((l) => l())

export function browserOffline(): boolean {
  return typeof navigator !== 'undefined' && navigator.onLine === false
}

export function isReachable(): boolean {
  return !browserOffline() && !failing
}

/** Called by the API client: true when a request got no answer, false when one did. */
export function noteNetwork(noAnswer: boolean): void {
  if (failing === noAnswer) return
  failing = noAnswer
  notify()
}

export function subscribeNetwork(fn: () => void): () => void {
  if (listeners.size === 0 && typeof window !== 'undefined') {
    window.addEventListener('online', onBrowser)
    window.addEventListener('offline', onBrowser)
  }
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
    if (listeners.size === 0 && typeof window !== 'undefined') {
      window.removeEventListener('online', onBrowser)
      window.removeEventListener('offline', onBrowser)
    }
  }
}

function onBrowser(): void {
  // Back online: give requests a fresh chance instead of trusting the last failure.
  if (!browserOffline()) failing = false
  notify()
}

/** For components: re-renders when reachability changes. */
export function useReachable(): boolean {
  return useSyncExternalStore(subscribeNetwork, isReachable, () => true)
}
