import type { RouteObject } from 'react-router'
import { BookLayout } from '@/layouts/BookLayout'
import { DaysIndexRedirect } from '@/layouts/DaysIndexRedirect'
import { ItemByIdRedirect } from '@/layouts/ItemByIdRedirect'
import { RootLayout, type RouteHandle } from '@/layouts/RootLayout'
// The two first screens load with the app: 我的旅书 and a book's 今天.
import { HomePage } from '@/pages/home/HomePage'
import { NotFoundPage } from '@/pages/placeholder/NotFoundPage'
import { TodayPage } from '@/pages/today/TodayPage'
import { AppErrorPage } from './AppErrorPage'
import { PageLoading } from './PageLoading'
import { pageModules, type PageName } from './pageModules'
import { patterns } from './paths'

/**
 * Every other page is its own chunk, loaded by the router before it switches:
 * the current page stays on screen (with the progress line in RootLayout)
 * until the next one can draw, instead of a generic "loading" page in between.
 */
const lazy = (name: PageName) => async () => ({ Component: await pageModules[name]() })

/** Every route in ui.md §1; anything else is 找不到这一页. */
export const appRoutes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <AppErrorPage />,
    // Only when the app is opened straight on a page whose code is not here yet.
    hydrateFallbackElement: <PageLoading />,
    children: [
      { path: patterns.home, element: <HomePage /> },
      { path: patterns.newBook, lazy: lazy('newBook') },
      { path: patterns.join, lazy: lazy('join') },
      { path: patterns.claim, lazy: lazy('claim') },
      { path: patterns.connectAi, lazy: lazy('connectAi') },
      { path: patterns.share, lazy: lazy('publicBook') },
      {
        path: patterns.book,
        element: <BookLayout notFound={<NotFoundPage />} />,
        children: [
          { index: true, element: <TodayPage /> },
          { path: 'days', element: <DaysIndexRedirect /> },
          {
            path: 'days/:date',
            lazy: lazy('itinerary'),
            handle: { layout: 'wide' } satisfies RouteHandle,
            // The item detail: the same page (ItineraryPage reads it with useMatch), so on a wide
            // screen the day stays mounted beside it; on a phone it is a page of its own.
            children: [{ path: 'items/:itemId', element: null }],
          },
          { path: 'days/:date/route', lazy: lazy('route') },
          { path: 'items/:itemId', element: <ItemByIdRedirect /> },
          { path: 'bookings', lazy: lazy('bookings') },
          { path: 'activity', lazy: lazy('activity') },
          { path: 'ledger', lazy: lazy('ledger') },
          { path: 'ledger/tax-refunds', lazy: lazy('taxRefunds') },
          { path: 'history', lazy: lazy('history') },
          { path: 'inbox', lazy: lazy('inbox') },
          { path: 'book', lazy: lazy('reader') },
          { path: 'book/pages', lazy: lazy('bookPages') },
          { path: 'book/journal/:date', lazy: lazy('journal') },
          { path: 'book/share', lazy: lazy('shareSettings') },
          { path: 'album', lazy: lazy('album') },
          { path: 'settings', lazy: lazy('settings') },
        ],
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]
