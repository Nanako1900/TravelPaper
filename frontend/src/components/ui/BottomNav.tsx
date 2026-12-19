import type { ComponentType, SVGProps } from 'react'
import { NavLink } from 'react-router'
import { routes } from '@/app/paths'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { BookIcon, CalendarIcon, LedgerIcon, TodayIcon } from './icons'

interface Tab {
  to: string
  label: string
  Icon: ComponentType<SVGProps<SVGSVGElement>>
  /** Match only the exact path (今天 is the book root). */
  end?: boolean
  /** Other paths that should light this tab. */
  alsoActive?: RegExp
}

/** 今天 / 行程 / 账本 / 旅书. The current one is blue and bold, and has aria-current (ui.md §6). */
export function BottomNav({ bookId, pathname }: { bookId: string; pathname: string }) {
  const tabs: Tab[] = [
    { to: routes.today(bookId), label: copy.nav.today, Icon: TodayIcon, end: true },
    {
      to: routes.itinerary(bookId),
      label: copy.nav.itinerary,
      Icon: CalendarIcon,
      alsoActive: /\/(days|bookings|activity|history|inbox)(\/|$)/,
    },
    { to: routes.ledger(bookId), label: copy.nav.ledger, Icon: LedgerIcon },
    { to: routes.book(bookId), label: copy.nav.book, Icon: BookIcon },
  ]
  return (
    <nav
      aria-label={copy.nav.label}
      className="sticky bottom-0 z-30 flex border-t border-line bg-surface px-2 pb-[max(10px,env(safe-area-inset-bottom))] pt-1.5"
    >
      {tabs.map(({ to, label, Icon, end, alsoActive }) => {
        const extra = alsoActive?.test(pathname) ?? false
        return (
          <NavLink
            key={label}
            to={to}
            end={end}
            aria-current={extra ? 'page' : undefined}
            className={({ isActive }) =>
              cn(
                'flex min-h-12 flex-1 flex-col items-center justify-center gap-[3px] text-nav no-underline',
                isActive || extra ? 'font-bold text-accent hover:text-accent' : 'font-medium text-ink-2 hover:text-ink',
              )
            }
          >
            <Icon />
            {label}
          </NavLink>
        )
      })}
    </nav>
  )
}
