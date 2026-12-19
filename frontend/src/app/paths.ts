/**
 * Route patterns (ui.md §1) and builders. Pages link with `routes.x(...)`,
 * never with hand-built strings.
 */
export const patterns = {
  home: '/',
  newBook: '/new',
  join: '/join/:token',
  claim: '/join/:token/claim',
  connectAi: '/me/ai',
  share: '/s/:token',
  book: '/b/:bookId',
  day: '/b/:bookId/days/:date',
  route: '/b/:bookId/days/:date/route',
  bookings: '/b/:bookId/bookings',
  activity: '/b/:bookId/activity',
  ledger: '/b/:bookId/ledger',
  taxRefunds: '/b/:bookId/ledger/tax-refunds',
  history: '/b/:bookId/history',
  inbox: '/b/:bookId/inbox',
  reader: '/b/:bookId/book',
  settings: '/b/:bookId/settings',
} as const

const b = (bookId: string) => `/b/${encodeURIComponent(bookId)}`

export const routes = {
  home: () => '/',
  newBook: () => '/new',
  join: (token: string) => `/join/${encodeURIComponent(token)}`,
  claim: (token: string) => `/join/${encodeURIComponent(token)}/claim`,
  connectAi: () => '/me/ai',
  today: (bookId: string) => b(bookId),
  /** Without a date: redirects to today (during the trip) or the first day. */
  itinerary: (bookId: string) => `${b(bookId)}/days`,
  day: (bookId: string, date: string) => `${b(bookId)}/days/${date}`,
  route: (bookId: string, date: string) => `${b(bookId)}/days/${date}/route`,
  bookings: (bookId: string) => `${b(bookId)}/bookings`,
  activity: (bookId: string) => `${b(bookId)}/activity`,
  ledger: (bookId: string) => `${b(bookId)}/ledger`,
  taxRefunds: (bookId: string) => `${b(bookId)}/ledger/tax-refunds`,
  history: (bookId: string) => `${b(bookId)}/history`,
  inbox: (bookId: string) => `${b(bookId)}/inbox`,
  book: (bookId: string) => `${b(bookId)}/book`,
  /** 这本书的设置: name, members, invite link, archive, delete. */
  settings: (bookId: string) => `${b(bookId)}/settings`,
}
