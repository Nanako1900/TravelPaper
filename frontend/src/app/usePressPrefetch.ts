import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

/**
 * Pressing an in-app link (finger down, before it lifts) or hovering it with a
 * mouse starts loading that page's code and data, so the switch after the
 * tap usually has nothing left to wait for. One listener for every list.
 */
export function usePressPrefetch(): void {
  const client = useQueryClient()
  useEffect(() => {
    const warm = (e: Event) => {
      const a = e.target instanceof Element ? e.target.closest('a[href]') : null
      if (!(a instanceof HTMLAnchorElement) || a.origin !== window.location.origin || a.target === '_blank') return
      if (a.pathname === window.location.pathname) return
      const path = a.pathname
      void import('./prefetch').then((m) => m.prefetchPath(client, path)).catch(() => undefined)
    }
    const hover = (e: PointerEvent) => {
      if (e.pointerType === 'mouse') warm(e)
    }
    document.addEventListener('pointerdown', warm, { passive: true, capture: true })
    document.addEventListener('pointerover', hover, { passive: true })
    document.addEventListener('focusin', warm)
    return () => {
      document.removeEventListener('pointerdown', warm, { capture: true })
      document.removeEventListener('pointerover', hover)
      document.removeEventListener('focusin', warm)
    }
  }, [client])
}
