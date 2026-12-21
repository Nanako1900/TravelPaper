/**
 * Every TanStack Query key in the app comes from here, so invalidation is
 * predictable: `keys.book(id)` is the prefix of everything inside that book.
 */
export const keys = {
  me: ['me'] as const,
  books: ['books'] as const,
  book: (bookId: string) => ['book', bookId] as const,
  day: (bookId: string, date: string) => ['book', bookId, 'day', date] as const,
  /** One item by id, to find its day (a 提醒 that names only the item). */
  item: (bookId: string, itemId: string) => ['book', bookId, 'item', itemId] as const,
  /** GET /books/{id}/completeness?date=: what a day still lacks (milestone 7). */
  completeness: (bookId: string, date: string) => ['book', bookId, 'completeness', date] as const,
  bookings: (bookId: string) => ['book', bookId, 'bookings'] as const,
  /** GET /books/{id}/members: everyone, including those who left or were removed. */
  members: (bookId: string) => ['book', bookId, 'members'] as const,
  invite: (bookId: string) => ['book', bookId, 'invite'] as const,
  changes: (bookId: string) => ['book', bookId, 'changes'] as const,
  changeFeed: (bookId: string) => ['book', bookId, 'changes', 'feed'] as const,
  heldChanges: (bookId: string) => ['book', bookId, 'changes', 'held'] as const,
  changeSet: (bookId: string, changeSetId: string) => ['book', bookId, 'changes', 'set', changeSetId] as const,
  trash: (bookId: string) => ['book', bookId, 'trash'] as const,
  inviteCover: (token: string) => ['invite', token] as const,
  /** Milestone 2. Every ledger read starts with this, so one invalidation refreshes them all. */
  ledger: (bookId: string) => ['book', bookId, 'ledger'] as const,
  expenses: (bookId: string, filters: Record<string, string> = {}) =>
    ['book', bookId, 'ledger', 'expenses', filters] as const,
  expense: (bookId: string, id: string) => ['book', bookId, 'ledger', 'expense', id] as const,
  balances: (bookId: string) => ['book', bookId, 'ledger', 'balances'] as const,
  settlement: (bookId: string) => ['book', bookId, 'ledger', 'settlement'] as const,
  rates: (bookId: string) => ['book', bookId, 'ledger', 'rates'] as const,
  budget: (bookId: string) => ['book', bookId, 'ledger', 'budget'] as const,
  taxRefunds: (bookId: string) => ['book', bookId, 'ledger', 'tax-refunds'] as const,
  /** GET /me/attention: across every book. */
  attention: ['me', 'attention'] as const,
  /** Milestone 4. Every attachment read starts with this. */
  attachments: (bookId: string) => ['book', bookId, 'attachments'] as const,
  inbox: (bookId: string) => ['book', bookId, 'attachments', 'inbox'] as const,
  attachmentsOn: (bookId: string, type: string, id: string) => ['book', bookId, 'attachments', 'on', type, id] as const,
  attachment: (bookId: string, id: string) => ['book', bookId, 'attachments', 'one', id] as const,
  /** The bytes behind an authenticated `/content` or `/thumb` URL. */
  attachmentFile: (bookId: string, url: string) => ['book', bookId, 'attachments', 'file', url] as const,
  /** Milestone 5: 旅书阅读, 页面, 手记, 只读链接. */
  pages: (bookId: string) => ['book', bookId, 'pages'] as const,
  journal: (bookId: string, date: string) => ['book', bookId, 'journal', date] as const,
  share: (bookId: string) => ['book', bookId, 'share'] as const,
  publicBook: (token: string) => ['public-book', token] as const,
  /** Milestone 3. Snapshots and comparisons live under the book, so every write refreshes them. */
  snapshots: (bookId: string) => ['book', bookId, 'snapshots'] as const,
  compare: (bookId: string, params: Record<string, string>) => ['book', bookId, 'compare', params] as const,
  aiConnections: ['me', 'ai-connections'] as const,
  /** Milestone 8: 共享图册. Every album read starts with this. */
  album: (bookId: string) => ['book', bookId, 'album'] as const,
  albumSummary: (bookId: string) => ['book', bookId, 'album', 'summary'] as const,
  /** Ready photos for one filter (paged). */
  albumPhotos: (bookId: string, filter: Record<string, string>) => ['book', bookId, 'album', 'photos', filter] as const,
  /** My unfinished registrations (`state=uploading`) and my deleted photos I can still restore. */
  albumMine: (bookId: string, state: 'uploading' | 'deleted') => ['book', bookId, 'album', 'mine', state] as const,
}
