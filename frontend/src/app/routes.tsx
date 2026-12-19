import { lazy, Suspense, type ComponentType, type LazyExoticComponent } from 'react'
import type { RouteObject } from 'react-router'
import { BookLayout } from '@/layouts/BookLayout'
import { DaysIndexRedirect } from '@/layouts/DaysIndexRedirect'
import { RootLayout, type RouteHandle } from '@/layouts/RootLayout'
// The two first screens load with the app: 我的旅书 and a book's 今天.
import { HomePage } from '@/pages/home/HomePage'
import { NotFoundPage } from '@/pages/placeholder/NotFoundPage'
import { PlaceholderPage, type PlaceholderName } from '@/pages/placeholder/PlaceholderPage'
import { TodayPage } from '@/pages/today/TodayPage'
import { PageLoading } from './PageLoading'
import { patterns } from './paths'

/** Every other page is its own chunk, fetched the first time it is opened. */
function page<K extends string>(
  load: () => Promise<Record<K, ComponentType>>,
  name: K,
): LazyExoticComponent<ComponentType> {
  return lazy(() => load().then((m) => ({ default: m[name] })))
}

const ActivityPage = page(() => import('@/pages/activity/ActivityPage'), 'ActivityPage')
const BookingsPage = page(() => import('@/pages/bookings/BookingsPage'), 'BookingsPage')
const ItineraryPage = page(() => import('@/pages/itinerary/ItineraryPage'), 'ItineraryPage')
const LedgerPage = page(() => import('@/pages/ledger/LedgerPage'), 'LedgerPage')
const TaxRefundsPage = page(() => import('@/pages/tax-refunds/TaxRefundsPage'), 'TaxRefundsPage')
const ClaimPage = page(() => import('@/pages/join/ClaimPage'), 'ClaimPage')
const JoinPage = page(() => import('@/pages/join/JoinPage'), 'JoinPage')
const NewBookPage = page(() => import('@/pages/new-book/NewBookPage'), 'NewBookPage')
const RoutePage = page(() => import('@/pages/route/RoutePage'), 'RoutePage')
const SettingsPage = page(() => import('@/pages/settings/SettingsPage'), 'SettingsPage')
const InboxPage = page(() => import('@/pages/inbox/InboxPage'), 'InboxPage')
// Milestone 5: 旅书阅读, 页面, 手记, 只读链接.
const ReaderPage = page(() => import('@/pages/book/ReaderPage'), 'ReaderPage')
const PagesPage = page(() => import('@/pages/book/PagesPage'), 'PagesPage')
const JournalPage = page(() => import('@/pages/book/JournalPage'), 'JournalPage')
const ShareSettingsPage = page(() => import('@/pages/share/ShareSettingsPage'), 'ShareSettingsPage')
const PublicBookPage = page(() => import('@/pages/public/PublicBookPage'), 'PublicBookPage')

const lazyPage = (Page: LazyExoticComponent<ComponentType>) => (
  <Suspense fallback={<PageLoading />}>
    <Page />
  </Suspense>
)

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
      { path: patterns.newBook, element: lazyPage(NewBookPage) },
      { path: patterns.join, element: lazyPage(JoinPage) },
      { path: patterns.claim, element: lazyPage(ClaimPage) },
      { path: patterns.connectAi, element: p('connectAi', 3) },
      { path: patterns.share, element: lazyPage(PublicBookPage) },
      {
        path: patterns.book,
        element: <BookLayout notFound={<NotFoundPage />} />,
        children: [
          { index: true, element: <TodayPage /> },
          { path: 'days', element: <DaysIndexRedirect /> },
          {
            path: 'days/:date',
            element: lazyPage(ItineraryPage),
            handle: { layout: 'wide' } satisfies RouteHandle,
          },
          { path: 'days/:date/route', element: lazyPage(RoutePage) },
          { path: 'bookings', element: lazyPage(BookingsPage) },
          { path: 'activity', element: lazyPage(ActivityPage) },
          { path: 'ledger', element: lazyPage(LedgerPage) },
          { path: 'ledger/tax-refunds', element: lazyPage(TaxRefundsPage) },
          { path: 'history', element: p('history', 3) },
          { path: 'inbox', element: lazyPage(InboxPage) },
          { path: 'book', element: lazyPage(ReaderPage) },
          { path: 'book/pages', element: lazyPage(PagesPage) },
          { path: 'book/journal/:date', element: lazyPage(JournalPage) },
          { path: 'book/share', element: lazyPage(ShareSettingsPage) },
          { path: 'settings', element: lazyPage(SettingsPage) },
        ],
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]
