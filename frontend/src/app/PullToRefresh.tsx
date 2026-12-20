import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { copy } from '@/copy'
import { isStandalone } from '@/lib/standalone'
import { canStartPull, PULL_TRIGGER, pullDistance } from './pull'

const t = copy.ui.pull
/** The 正在刷新 line stays at least this long, so a fast answer does not just flash. */
const MIN_BUSY_MS = 500

type Phase = 'idle' | 'pulling' | 'refreshing'

/**
 * Pull down at the top of any page to fetch everything again. Only when the
 * app was opened from the home screen: there the browser's own reload is
 * gone; in a browser tab Safari already has one.
 */
export function PullToRefresh() {
  const client = useQueryClient()
  const [phase, setPhase] = useState<Phase>('idle')
  const [distance, setDistance] = useState(0)
  const busy = useRef(false)
  const [enabled] = useState(isStandalone)

  useEffect(() => {
    if (!enabled) return
    let start: { x: number; y: number } | null = null
    let dist = 0

    const reset = () => {
      start = null
      dist = 0
      setDistance(0)
      setPhase((p) => (p === 'pulling' ? 'idle' : p))
    }
    const onStart = (e: TouchEvent) => {
      const touch = e.touches[0]
      if (busy.current || e.touches.length !== 1 || !touch || !canStartPull(e.target, window.scrollY)) return
      start = { x: touch.clientX, y: touch.clientY }
      dist = 0
    }
    const onMove = (e: TouchEvent) => {
      const touch = e.touches[0]
      if (!start || !touch) return
      const dy = touch.clientY - start.y
      const dx = Math.abs(touch.clientX - start.x)
      // Sideways (a row of days) or back up the page: not a pull.
      if (dy <= 0 || (dist === 0 && dx > dy) || window.scrollY > 0) return reset()
      dist = pullDistance(dy)
      setDistance(dist)
      setPhase('pulling')
    }
    const onEnd = () => {
      if (!start) return
      const go = dist >= PULL_TRIGGER
      reset()
      if (!go) return
      busy.current = true
      setPhase('refreshing')
      const shown = new Promise((r) => setTimeout(r, MIN_BUSY_MS))
      void Promise.all([client.invalidateQueries(), shown]).finally(() => {
        busy.current = false
        setPhase('idle')
      })
    }
    document.addEventListener('touchstart', onStart, { passive: true })
    document.addEventListener('touchmove', onMove, { passive: true })
    document.addEventListener('touchend', onEnd)
    document.addEventListener('touchcancel', reset)
    return () => {
      document.removeEventListener('touchstart', onStart)
      document.removeEventListener('touchmove', onMove)
      document.removeEventListener('touchend', onEnd)
      document.removeEventListener('touchcancel', reset)
    }
  }, [client, enabled])

  if (!enabled) return null
  const ready = distance >= PULL_TRIGGER
  const label = phase === 'refreshing' ? t.refreshing : ready ? t.release : t.pull
  const offset = phase === 'refreshing' ? PULL_TRIGGER : distance
  return (
    <div
      role="status"
      aria-live="polite"
      data-pull-refresh=""
      className="pointer-events-none fixed inset-x-0 top-[env(safe-area-inset-top)] z-50 flex justify-center print:hidden"
    >
      {phase !== 'idle' && (
        <div
          style={{ transform: `translateY(${offset - 40}px)`, opacity: Math.min(1, offset / PULL_TRIGGER) }}
          className="rounded-pill border border-line bg-surface px-4 py-1.5 text-secondary text-ink-2"
        >
          {phase === 'refreshing' ? label : <span aria-hidden="true">{label}</span>}
        </div>
      )}
    </div>
  )
}
