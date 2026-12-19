import type { HTMLAttributes } from 'react'
import { cn } from '@/lib/cn'

type CardProps = HTMLAttributes<HTMLElement> & {
  /** `default` = 16px padding; `none` for lists whose rows carry their own padding. */
  padding?: 'default' | 'none'
  as?: 'div' | 'section' | 'article'
}

/** White, 1px border, 14px radius, no shadow (ui.md §5). */
export function Card({ padding = 'default', as: As = 'div', className, ...rest }: CardProps) {
  return (
    <As
      className={cn('rounded-card border border-line bg-surface', padding === 'default' && 'p-card', className)}
      {...rest}
    />
  )
}

/** A row inside a list card, separated by the divider color. */
export function CardRow({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn('flex items-center gap-3 border-b border-divider px-4 py-3.5 last:border-b-0', className)}
      {...rest}
    />
  )
}
