import type { QueryClient } from '@tanstack/react-query'
import { bookingsQuery } from '@/api/bookings'
import { bookQuery, membersQuery } from '@/api/books'
import { dayQuery } from '@/api/days'
import { expensePagesQuery, expensesQuery } from '@/api/expenses'
import { journalQuery } from '@/api/journal'
import { balancesQuery, budgetQuery, ratesQuery, settlementQuery, taxRefundsQuery } from '@/api/ledger'
import { pagesQuery } from '@/api/pages'
import type { BookOverview } from '@/api/types'
import { keepBookVouchers } from '@/features/vouchers/runtime'
import { isReachable } from '@/lib/network'

/**
 * Inside a book, with a network, when the app has nothing else to do: fetch
 * the whole book once so it opens without one later (README "Offline") —
 * every day and its 手记, the bookings and their vouchers, the members, the
 * ledger, the 旅书 pages. Two requests at a time, at most once per book per
 * `WARM_EVERY_MS`; never with Save-Data or a 2G link (app/prefetch.ts
 * decides that before calling). The answers land in the query cache, which
 * keeps them on the device (app/localCache).
 */
export const WARM_EVERY_MS = 2 * 60 * 60_000
const KEY = (bookId: string) => `tp:warm:${bookId}`

function lastWarm(bookId: string): number {
  try {
    return Number(localStorage.getItem(KEY(bookId)) ?? 0)
  } catch {
    return 0
  }
}

function markWarm(bookId: string): void {
  try {
    localStorage.setItem(KEY(bookId), String(Date.now()))
  } catch {
    // storage blocked: warm again next time
  }
}

type Task = () => Promise<unknown>

/** Run `tasks` two at a time; stop at the first failure (no network: try another time). */
async function inPairs(tasks: Task[], stopped: () => boolean): Promise<boolean> {
  let next = 0
  let ok = true
  const worker = async () => {
    while (ok && !stopped() && next < tasks.length) {
      const task = tasks[next++]!
      await task().catch(() => {
        ok = false
      })
    }
  }
  await Promise.all([worker(), worker()])
  return ok && !stopped()
}

/** The tasks for one book, in the order a person without a network needs them. */
export function warmTasks(client: QueryClient, overview: BookOverview): Task[] {
  const id = overview.book.id
  // `retry: false`: a warm-up that gets no answer stops; it does not queue behind the pages' own retries.
  const get =
    <T extends { queryKey: readonly unknown[] }>(q: T) =>
    () =>
      client.fetchQuery({ ...(q as Parameters<QueryClient['fetchQuery']>[0]), retry: false, staleTime: 60_000 })
  return [
    get(bookQuery(id)),
    get(bookingsQuery(id)),
    get(membersQuery(id)),
    get(balancesQuery(id)),
    get(settlementQuery(id)),
    get(ratesQuery(id)),
    get(budgetQuery(id)),
    get(expensesQuery(id)),
    () => client.fetchInfiniteQuery({ ...expensePagesQuery(id), retry: false, staleTime: 60_000 }),
    get(taxRefundsQuery(id)),
    get(pagesQuery(id)),
    ...overview.days.flatMap((d) => [get(dayQuery(id, d.date)), get(journalQuery(id, d.date))]),
    () => keepBookVouchers(client, id),
  ]
}

/** Returns a stop function (leaving the book stops the rest). */
export function warmBook(client: QueryClient, overview: BookOverview): () => void {
  const id = overview.book.id
  let stopped = false
  if (!isReachable() || Date.now() - lastWarm(id) < WARM_EVERY_MS) return () => undefined
  void inPairs(warmTasks(client, overview), () => stopped || !isReachable()).then((done) => {
    if (done) markWarm(id)
  })
  return () => {
    stopped = true
  }
}
