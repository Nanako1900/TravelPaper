import type { QueryClient } from '@tanstack/react-query'
import { albumPhotosQuery, albumSummaryQuery } from '@/api/album'
import { bookingsQuery } from '@/api/bookings'
import { bookQuery, booksQuery, membersQuery } from '@/api/books'
import { dayQuery } from '@/api/days'
import { expensePagesQuery, expensesQuery } from '@/api/expenses'
import { journalQuery } from '@/api/journal'
import { balancesQuery, budgetQuery, ratesQuery, settlementQuery, taxRefundsQuery } from '@/api/ledger'
import { pagesQuery } from '@/api/pages'
import type { BookOverview } from '@/api/types'
import { patterns } from './paths'

/**
 * The data half of prefetch.ts, in its own chunk: it reaches into many API
 * modules that would otherwise all join the first-screen bundle.
 */
export type Warm = (client: QueryClient, params: Record<string, string | undefined>) => void

const book = (client: QueryClient, bookId: string) => client.prefetchQuery(bookQuery(bookId))

/** What each page shows first, by route. Keep in step with the pages' own queries. */
export const DATA: Record<string, Warm> = {
  [patterns.home]: (c) => void c.prefetchQuery(booksQuery()),
  [patterns.book]: (c, p) => void book(c, p.bookId!),
  [patterns.day]: (c, p) => {
    void book(c, p.bookId!)
    void c.prefetchQuery(dayQuery(p.bookId!, p.date!))
    void c.prefetchQuery(bookingsQuery(p.bookId!))
  },
  // The item detail reads its day (item, legs) and the bookings, like the day itself.
  [patterns.item]: (c, p) => {
    void book(c, p.bookId!)
    void c.prefetchQuery(dayQuery(p.bookId!, p.date!))
    void c.prefetchQuery(bookingsQuery(p.bookId!))
  },
  [patterns.route]: (c, p) => void c.prefetchQuery(dayQuery(p.bookId!, p.date!)),
  [patterns.bookings]: (c, p) => void c.prefetchQuery(bookingsQuery(p.bookId!)),
  [patterns.ledger]: (c, p) => {
    const id = p.bookId!
    void c.prefetchQuery(balancesQuery(id))
    void c.prefetchQuery(settlementQuery(id))
    void c.prefetchQuery(ratesQuery(id))
    void c.prefetchQuery(budgetQuery(id))
    void c.prefetchQuery(membersQuery(id))
    void c.prefetchQuery(expensesQuery(id))
    void c.prefetchInfiniteQuery(expensePagesQuery(id))
  },
  [patterns.taxRefunds]: (c, p) => void c.prefetchQuery(taxRefundsQuery(p.bookId!)),
  [patterns.reader]: (c, p) => {
    const id = p.bookId!
    void c.prefetchQuery(pagesQuery(id))
    const overview = c.getQueryData<BookOverview>(bookQuery(id).queryKey)
    for (const d of overview?.days ?? []) {
      void c.prefetchQuery(dayQuery(id, d.date))
      void c.prefetchQuery(journalQuery(id, d.date))
    }
  },
  // 图册 opens on everything: the counts and the first 100 photos.
  [patterns.album]: (c, p) => {
    void c.prefetchQuery(albumSummaryQuery(p.bookId!))
    void c.prefetchInfiniteQuery(albumPhotosQuery(p.bookId!, {}))
  },
  [patterns.bookPages]: (c, p) => void c.prefetchQuery(pagesQuery(p.bookId!)),
  [patterns.journal]: (c, p) => void c.prefetchQuery(journalQuery(p.bookId!, p.date!)),
}
