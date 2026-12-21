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
  /** One item of the itinerary, read (README "Item detail"); `?edit=1` opens its editor. */
  item: '/b/:bookId/days/:date/items/:itemId',
  /** An item when only its id is known (a 提醒): looks up its day, then replaces itself with `item`. */
  itemById: '/b/:bookId/items/:itemId',
  bookings: '/b/:bookId/bookings',
  activity: '/b/:bookId/activity',
  ledger: '/b/:bookId/ledger',
  taxRefunds: '/b/:bookId/ledger/tax-refunds',
  history: '/b/:bookId/history',
  inbox: '/b/:bookId/inbox',
  reader: '/b/:bookId/book',
  settings: '/b/:bookId/settings',
  /** Milestone 5. Under the 旅书 so its tab stays lit; the read-only link is per book. */
  bookPages: '/b/:bookId/book/pages',
  journal: '/b/:bookId/book/journal/:date',
  shareSettings: '/b/:bookId/book/share',
  /** Milestone 8: 图册, a bottom tab of its own; `?date=` / `?item=` / `?unsorted=1` filter it. */
  album: '/b/:bookId/album',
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
  /** An item's detail; `edit` opens its editor over it. */
  item: (bookId: string, date: string, itemId: string, q: { edit?: boolean } = {}) =>
    `${b(bookId)}/days/${date}/items/${encodeURIComponent(itemId)}${q.edit ? '?edit=1' : ''}`,
  itemById: (bookId: string, itemId: string) => `${b(bookId)}/items/${encodeURIComponent(itemId)}`,
  bookings: (bookId: string) => `${b(bookId)}/bookings`,
  activity: (bookId: string) => `${b(bookId)}/activity`,
  ledger: (bookId: string) => `${b(bookId)}/ledger`,
  taxRefunds: (bookId: string) => `${b(bookId)}/ledger/tax-refunds`,
  history: (bookId: string) => `${b(bookId)}/history`,
  inbox: (bookId: string) => `${b(bookId)}/inbox`,
  book: (bookId: string) => `${b(bookId)}/book`,
  /** 这本书的设置: name, members, invite link, archive, delete. */
  settings: (bookId: string) => `${b(bookId)}/settings`,
  /** Milestone 5. */
  bookPages: (bookId: string) => `${b(bookId)}/book/pages`,
  journal: (bookId: string, date: string) => `${b(bookId)}/book/journal/${date}`,
  shareSettings: (bookId: string) => `${b(bookId)}/book/share`,
  /** 图册, maybe only one day or one 景点 (an item, on its day); `upload` opens 传照片 at once. */
  album: (bookId: string, q: { date?: string; item?: string; upload?: boolean } = {}) => {
    const params = new URLSearchParams()
    if (q.date) params.set('date', q.date)
    if (q.item) params.set('item', q.item)
    if (q.upload) params.set('upload', '1')
    const qs = params.toString()
    return `${b(bookId)}/album${qs ? `?${qs}` : ''}`
  },
  /** The public read-only page (`patterns.share`), opened without login. */
  publicBook: (token: string) => `/s/${encodeURIComponent(token)}`,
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
