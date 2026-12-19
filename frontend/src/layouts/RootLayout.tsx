import { Outlet, ScrollRestoration, useMatches } from 'react-router'
import { cn } from '@/lib/cn'

/** What a route may ask of the shell, via its `handle`. */
export interface RouteHandle {
  /** `wide`: from 1024px the column grows to 1040px (the itinerary's two columns, ui.md §2). */
  layout?: 'wide'
}

/**
 * Phone-first column: full width on phones, 480px centred on larger screens
 * (ui.md §2). A route whose handle says `layout: 'wide'` gets up to 1040px
 * from 1024px on, keeping 24px either side.
 */
export function RootLayout() {
  const wide = useMatches().some((m) => (m.handle as RouteHandle | undefined)?.layout === 'wide')
  return (
    <div
      className={cn(
        'mx-auto flex min-h-dvh w-full max-w-content flex-col bg-ground',
        wide && 'min-[1024px]:max-w-wide',
      )}
    >
      <Outlet />
      <ScrollRestoration />
    </div>
  )
}
