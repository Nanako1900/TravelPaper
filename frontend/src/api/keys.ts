/**
 * Every TanStack Query key in the app comes from here, so invalidation is
 * predictable: `keys.book(id)` is the prefix of everything inside that book.
 */
export const keys = {
  me: ['me'] as const,
  books: ['books'] as const,
  book: (bookId: string) => ['book', bookId] as const,
  day: (bookId: string, date: string) => ['book', bookId, 'day', date] as const,
  bookings: (bookId: string) => ['book', bookId, 'bookings'] as const,
  invite: (bookId: string) => ['book', bookId, 'invite'] as const,
  changes: (bookId: string) => ['book', bookId, 'changes'] as const,
  changeFeed: (bookId: string) => ['book', bookId, 'changes', 'feed'] as const,
  heldChanges: (bookId: string) => ['book', bookId, 'changes', 'held'] as const,
  changeSet: (bookId: string, changeSetId: string) => ['book', bookId, 'changes', 'set', changeSetId] as const,
  trash: (bookId: string) => ['book', bookId, 'trash'] as const,
  inviteCover: (token: string) => ['invite', token] as const,
}
