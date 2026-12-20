import { lazy, Suspense, useState } from 'react'
import { Outlet, ScrollRestoration, useMatches, type Location } from 'react-router'
import { NavigationProgress } from '@/app/NavigationProgress'
import { isTabRoot } from '@/app/pagePlaces'
import { usePressPrefetch } from '@/app/usePressPrefetch'
import { cn } from '@/lib/cn'
import { isStandalone } from '@/lib/standalone'

// Only in the home-screen app (a browser tab has its own reload): its own chunk.
// Only matters a moment after launch: its own chunk.
const FreshnessNote = lazy(() => import('@/app/FreshnessNote').then((m) => ({ default: m.FreshnessNote })))
const PullToRefresh = lazy(() => import('@/app/PullToRefresh').then((m) => ({ default: m.PullToRefresh })))
// Service worker, outbox, kept vouchers (README "Offline"): after the first screen, in its own chunk.
const OfflineShell = lazy(() => import('@/app/offline/OfflineShell').then((m) => ({ default: m.OfflineShell })))

/** What a route may ask of the shell, via its `handle`. */
export interface RouteHandle {
  /** `wide`: from 1024px the column grows to 1040px (the itinerary's two columns, ui.md §2). */
  layout?: 'wide'
}

/**
 * Scroll positions: a tab's own page (and 我的旅书) keeps one per path, so
 * coming back to it by its tab or a 返回 link lands where you left it, like a
 * native tab bar; any other page keeps one per history entry.
 */
const scrollKey = (location: Location) => (isTabRoot(location.pathname) ? location.pathname : location.key)

/**
 * Phone-first column: full width on phones, 480px centred on larger screens
 * (ui.md §2). A route whose handle says `layout: 'wide'` gets up to 1040px
 * from 1024px on, keeping 24px either side.
 */
export function RootLayout() {
  const [standalone] = useState(isStandalone)
  const wide = useMatches().some((m) => (m.handle as RouteHandle | undefined)?.layout === 'wide')
  usePressPrefetch()
  return (
    <div
      className={cn(
        'mx-auto flex min-h-dvh w-full max-w-content flex-col bg-ground',
        wide && 'min-[1024px]:max-w-wide',
      )}
    >
      <NavigationProgress />
      <Outlet />
      <ScrollRestoration getKey={scrollKey} />
      <Suspense fallback={null}>
        <FreshnessNote />
        <OfflineShell />
      </Suspense>
      {standalone && (
        <Suspense fallback={null}>
          <PullToRefresh />
        </Suspense>
      )}
    </div>
  )
}
