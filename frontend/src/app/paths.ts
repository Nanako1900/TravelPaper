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
  /** 历史 opened on a comparison: `from` a snapshot (default: the 定稿) to now, maybe one day, maybe only AI's. */
  compare: (bookId: string, q: { from?: string; day?: string; ai?: boolean } = {}) => {
    const params = new URLSearchParams()
    if (q.from) params.set('from', q.from)
    if (q.day) params.set('day', q.day)
    if (q.ai) params.set('ai', '1')
    const qs = params.toString()
    return `${b(bookId)}/history${qs ? `?${qs}` : ''}#compare`
  },
}
