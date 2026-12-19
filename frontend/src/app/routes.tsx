import type { RouteObject } from 'react-router'
import { BookLayout } from '@/layouts/BookLayout'
import { DaysIndexRedirect } from '@/layouts/DaysIndexRedirect'
import { RootLayout } from '@/layouts/RootLayout'
import { ActivityPage } from '@/pages/activity/ActivityPage'
import { BookingsPage } from '@/pages/bookings/BookingsPage'
import { HomePage } from '@/pages/home/HomePage'
import { PlaceholderPage, type PlaceholderName } from '@/pages/placeholder/PlaceholderPage'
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
      { path: patterns.newBook, element: p('newBook', 1) },
      { path: patterns.join, element: p('join', 1) },
      { path: patterns.claim, element: p('claim', 1) },
      { path: patterns.connectAi, element: p('connectAi', 3) },
      { path: patterns.share, element: p('share', 5) },
      {
        path: patterns.book,
        element: <BookLayout />,
        children: [
          { index: true, element: <TodayPage /> },
          { path: 'days', element: <DaysIndexRedirect /> },
          { path: 'days/:date', element: p('day', 1) },
          { path: 'days/:date/route', element: p('route', 1) },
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
