import { lazy, Suspense, type ComponentType, type SVGProps } from 'react'
import { Link } from 'react-router'
import { routes } from '@/app/paths'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { BookIcon, CalendarIcon, LedgerIcon, PhotoIcon, TodayIcon } from './icons'

// 离线 · N 笔账待同步 · 现在同步 (README "Offline"): its own chunk, kept by the service worker.
const NavStatus = lazy(() => import('@/app/offline/NavStatus').then((m) => ({ default: m.NavStatus })))

interface Tab {
  to: string
  label: string
  Icon: ComponentType<SVGProps<SVGSVGElement>>
  /** Match only the exact path (今天 is the book root). */
  end?: boolean
  /** Other paths that should light this tab. */
  alsoActive?: RegExp
}

/** Already on the tab's own page (for 行程: any day, not a page under it). */
function isOnTabPage(pathname: string, to: string): boolean {
  const path = pathname.replace(/\/+$/, '')
  if (path === to) return true
  return to.endsWith('/days') && path.startsWith(`${to}/`) && !path.slice(to.length + 1).includes('/')
}

/** Tapping the tab you are on goes back to the top, like a native tab bar. */
function scrollToTop(): void {
  const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  window.scrollTo({ top: 0, behavior: reduce ? 'auto' : 'smooth' })
}

/** The tab's own path, or below it unless `end`. */
function isActive(pathname: string, to: string, end = false): boolean {
  const path = pathname.replace(/\/+$/, '')
  return path === to || (!end && path.startsWith(`${to}/`))
}

/**
 * 今天 / 行程 / 账本 / 图册 / 旅书. The current one is blue and bold, and has aria-current (ui.md §6).
 * It stays put while pages change under it (its own view-transition name).
 */
export function BottomNav({ bookId, pathname }: { bookId: string; pathname: string }) {
  const tabs: Tab[] = [
    {
      to: routes.today(bookId),
      label: copy.nav.today,
      Icon: TodayIcon,
      end: true,
      // 动态, 历史, 待整理 and the book's 设置 are reached from 今天.
      alsoActive: /\/(activity|history|inbox|settings)(\/|$)/,
    },
    {
      to: routes.itinerary(bookId),
      label: copy.nav.itinerary,
      Icon: CalendarIcon,
      // Every day, 这一天怎么走, and 预订清单.
      alsoActive: /\/(days|bookings)(\/|$)/,
    },
    { to: routes.ledger(bookId), label: copy.nav.ledger, Icon: LedgerIcon },
    { to: routes.album(bookId), label: copy.nav.album, Icon: PhotoIcon },
    { to: routes.book(bookId), label: copy.nav.book, Icon: BookIcon },
  ]
  return (
    <nav
      aria-label={copy.nav.label}
      className="sticky bottom-0 z-30 [view-transition-name:tp-bottom-nav] border-t border-line bg-surface px-2 pb-[max(10px,env(safe-area-inset-bottom))] pt-1.5 print:hidden"
    >
      <Suspense fallback={null}>
        <NavStatus />
      </Suspense>
      <div className="flex">
        {tabs.map(({ to, label, Icon, end, alsoActive }) => {
          const active = isActive(pathname, to, end) || (alsoActive?.test(pathname) ?? false)
          return (
            <Link
              key={label}
              to={to}
              aria-current={active ? 'page' : undefined}
              onClick={(e) => {
                if (!isOnTabPage(pathname, to)) return
                e.preventDefault()
                scrollToTop()
              }}
              className={cn(
                'flex min-h-12 min-w-0 flex-1 flex-col items-center justify-center gap-[3px] text-nav no-underline',
                active ? 'font-bold text-accent hover:text-accent' : 'font-medium text-ink-2 hover:text-ink',
              )}
            >
              <Icon />
              {label}
            </Link>
          )
        })}
      </div>
    </nav>
  )
}
