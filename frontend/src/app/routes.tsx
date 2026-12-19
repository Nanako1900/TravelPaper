import type { RouteObject } from 'react-router'
import { BookLayout } from '@/layouts/BookLayout'
import { DaysIndexRedirect } from '@/layouts/DaysIndexRedirect'
import { RootLayout, type RouteHandle } from '@/layouts/RootLayout'
import { ActivityPage } from '@/pages/activity/ActivityPage'
import { BookingsPage } from '@/pages/bookings/BookingsPage'
import { HomePage } from '@/pages/home/HomePage'
import { ItineraryPage } from '@/pages/itinerary/ItineraryPage'
import { ClaimPage } from '@/pages/join/ClaimPage'
import { JoinPage } from '@/pages/join/JoinPage'
import { NewBookPage } from '@/pages/new-book/NewBookPage'
import { PlaceholderPage, type PlaceholderName } from '@/pages/placeholder/PlaceholderPage'
import { RoutePage } from '@/pages/route/RoutePage'
import { TodayPage } from '@/pages/today/TodayPage'
import { patterns } from './paths'

const p = (name: PlaceholderName, milestone: number) => <PlaceholderPage name={name} milestone={milestone} />

/**
 * Every route in ui.md §1. Pages that are not built yet render a placeholder
 * naming the page and its milestone — replace the element when you build one.
 */
export const appRoutes: RouteObject[] = [
  {
    element: <RootLayout />,
    children: [
      { path: patterns.home, element: <HomePage /> },
      { path: patterns.newBook, element: <NewBookPage /> },
      { path: patterns.join, element: <JoinPage /> },
      { path: patterns.claim, element: <ClaimPage /> },
      { path: patterns.connectAi, element: p('connectAi', 3) },
      { path: patterns.share, element: p('share', 5) },
      {
        path: patterns.book,
        element: <BookLayout />,
        children: [
          { index: true, element: <TodayPage /> },
          { path: 'days', element: <DaysIndexRedirect /> },
          { path: 'days/:date', element: <ItineraryPage />, handle: { layout: 'wide' } satisfies RouteHandle },
          { path: 'days/:date/route', element: <RoutePage /> },
          { path: 'bookings', element: <BookingsPage /> },
          { path: 'activity', element: <ActivityPage /> },
          { path: 'ledger', element: p('ledger', 2) },
          { path: 'ledger/tax-refunds', element: p('taxRefunds', 2) },
          { path: 'history', element: p('history', 3) },
          { path: 'inbox', element: p('inbox', 4) },
          { path: 'book', element: p('book', 5) },
        ],
      },
      { path: '*', element: p('notFound', 0) },
    ],
  },
]
