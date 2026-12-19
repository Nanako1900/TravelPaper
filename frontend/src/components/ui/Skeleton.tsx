import { copy } from '@/copy'
import { cn } from '@/lib/cn'

/** A grey placeholder block. Loading states use these, never a full-page spinner (ui.md §7). */
export function Skeleton({ className }: { className?: string }) {
  return <span aria-hidden="true" className={cn('block rounded-[8px] bg-muted motion-safe:animate-pulse', className)} />
}

/** Wraps a page's skeleton so assistive tech hears "正在加载" once. */
export function LoadingRegion({ children }: { children: React.ReactNode }) {
  return (
    <div role="status" aria-busy="true" aria-live="polite">
      <span className="sr-only">{copy.common.loading}</span>
      {children}
    </div>
  )
}
