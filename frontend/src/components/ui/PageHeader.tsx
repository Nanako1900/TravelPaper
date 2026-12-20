import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { copy } from '@/copy'
import { ChevronLeftIcon } from './icons'

interface PageHeaderProps {
  title: ReactNode
  /** Small line above the title, e.g. the book's name. */
  eyebrow?: ReactNode
  /** Where "返回" goes. Omit for top-level pages. */
  backTo?: string
  /** At most one action (ui.md §6). */
  action?: ReactNode
}

/**
 * 返回 to a fixed place one level up: it works the same when the page was
 * opened straight from a link, and in the home-screen app, which has no back button.
 */
export function BackLink({ to, children }: { to: string; children?: ReactNode }) {
  return (
    <Link to={to} className="-ml-1 inline-flex min-h-target w-fit items-center gap-0.5 text-[14px] font-medium">
      <ChevronLeftIcon width={18} height={18} />
      {children ?? copy.common.back}
    </Link>
  )
}

export function PageHeader({ title, eyebrow, backTo, action }: PageHeaderProps) {
  return (
    <header className="flex items-start justify-between gap-3 px-page pt-4">
      <div className="flex min-w-0 flex-col gap-0.5">
        {backTo && <BackLink to={backTo} />}
        {eyebrow && <div className="text-label text-ink-3">{eyebrow}</div>}
        <h1 className="m-0 text-title font-bold">{title}</h1>
      </div>
      {action && <div className="flex flex-none items-center">{action}</div>}
    </header>
  )
}

/** Section heading inside a page: 17px bold, optional aside on the right. */
export function SectionHeading({ children, aside, id }: { children: ReactNode; aside?: ReactNode; id?: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <h2 id={id} className="m-0 text-section font-bold">
        {children}
      </h2>
      {aside && <div className="text-secondary text-ink-3">{aside}</div>}
    </div>
  )
}
