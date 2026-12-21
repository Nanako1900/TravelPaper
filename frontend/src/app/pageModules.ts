import type { ComponentType } from 'react'

/**
 * Every page that is its own chunk, by name. The route table loads them with
 * the route (`lazy`), and `prefetch.ts` warms them before they are opened.
 */
export const pageModules = {
  activity: () => import('@/pages/activity/ActivityPage').then((m) => m.ActivityPage),
  bookings: () => import('@/pages/bookings/BookingsPage').then((m) => m.BookingsPage),
  itinerary: () => import('@/pages/itinerary/ItineraryPage').then((m) => m.ItineraryPage),
  ledger: () => import('@/pages/ledger/LedgerPage').then((m) => m.LedgerPage),
  taxRefunds: () => import('@/pages/tax-refunds/TaxRefundsPage').then((m) => m.TaxRefundsPage),
  claim: () => import('@/pages/join/ClaimPage').then((m) => m.ClaimPage),
  join: () => import('@/pages/join/JoinPage').then((m) => m.JoinPage),
  newBook: () => import('@/pages/new-book/NewBookPage').then((m) => m.NewBookPage),
  route: () => import('@/pages/route/RoutePage').then((m) => m.RoutePage),
  settings: () => import('@/pages/settings/SettingsPage').then((m) => m.SettingsPage),
  inbox: () => import('@/pages/inbox/InboxPage').then((m) => m.InboxPage),
  reader: () => import('@/pages/book/ReaderPage').then((m) => m.ReaderPage),
  bookPages: () => import('@/pages/book/PagesPage').then((m) => m.PagesPage),
  journal: () => import('@/pages/book/JournalPage').then((m) => m.JournalPage),
  shareSettings: () => import('@/pages/share/ShareSettingsPage').then((m) => m.ShareSettingsPage),
  publicBook: () => import('@/pages/public/PublicBookPage').then((m) => m.PublicBookPage),
  connectAi: () => import('@/pages/connect-ai/ConnectAiPage').then((m) => m.ConnectAiPage),
  history: () => import('@/pages/history/HistoryPage').then((m) => m.HistoryPage),
  album: () => import('@/pages/album/AlbumPage').then((m) => m.AlbumPage),
} satisfies Record<string, () => Promise<ComponentType>>

export type PageName = keyof typeof pageModules
