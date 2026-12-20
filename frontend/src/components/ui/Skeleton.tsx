import { useEffect, useState } from 'react'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { useReachable } from '@/lib/network'

/** A grey placeholder block. Loading states use these, never a full-page spinner (ui.md §7). */
export function Skeleton({ className }: { className?: string }) {
  return <span aria-hidden="true" className={cn('block rounded-[8px] bg-muted motion-safe:animate-pulse', className)} />
}

/**
 * Wraps a page's skeleton so assistive tech hears "正在加载" once. Without a
 * network, what is still loading was never kept on this phone: after a
 * moment (code and kept answers arrive within it) it says so instead of
 * pulsing forever; it loads by itself once the network is back (README "Offline").
 */
export function LoadingRegion({ children }: { children: React.ReactNode }) {
  const reachable = useReachable()
  const [late, setLate] = useState(false)
  useEffect(() => {
    const id = setTimeout(() => setLate(true), 400)
    return () => clearTimeout(id)
  }, [])
  if (!reachable && late)
    return (
      <p role="status" className="mx-auto my-0 max-w-[300px] px-2 py-8 text-center text-secondary text-ink-2">
        {copy.offline.notSaved}
      </p>
    )
  return (
    <div role="status" aria-busy="true" aria-live="polite">
      <span className="sr-only">{copy.common.loading}</span>
      {children}
    </div>
  )
}
