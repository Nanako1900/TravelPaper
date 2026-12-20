import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'

/**
 * A block that may arrive after the page (a reminder, a list waiting for
 * confirmation): it opens and closes by growing its height smoothly instead
 * of pushing everything below it at once. Already shown on the first draw, it
 * is just there. "Reduce motion" makes the change instant. Put it where the
 * parent has no `gap` (an empty Reveal still takes a gap).
 */
export function Reveal({ show, children, className }: { show: boolean; children: ReactNode; className?: string }) {
  return (
    <div
      className={cn(
        'grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none',
        show ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
        className,
      )}
      aria-hidden={show ? undefined : true}
    >
      <div className="min-h-0 overflow-hidden">{show && children}</div>
    </div>
  )
}
