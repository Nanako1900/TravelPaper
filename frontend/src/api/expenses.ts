import {
  infiniteQueryOptions,
  queryOptions,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
  type InfiniteData,
  type QueryClient,
} from '@tanstack/react-query'
import { API_BASE, getAllPages, getJson, request } from './client'
import { ApiError, parseErrorEnvelope } from './errors'
import { keys } from './keys'
import type { Expense, ListResponse, TaxRefundOverview, TaxRefundStatus } from './types'

const enc = encodeURIComponent

/** GET /books/{id}/expenses filters (api.md 账本). `member_id`: paid for it or shares it. */
export interface ExpenseFilters {
  date?: string
  category?: string
  member_id?: string
  item_id?: string
  tax_refund?: 'any' | TaxRefundStatus
}

/** The fields a person writes. JSON Merge Patch on PATCH; on POST only `amount` is required. */
export type ExpenseFields = Pick<
  Expense,
  'date' | 'description' | 'category' | 'amount' | 'charged' | 'payers' | 'split' | 'item_id' | 'booking_id'
> & {
  /** Without the computed `hints`; PATCH may send part of it (merged one level down). */
  tax_refund: Omit<NonNullable<Expense['tax_refund']>, 'hints'> | null
}

export type ExpenseCreate = Partial<ExpenseFields> & Pick<ExpenseFields, 'amount'>
export type ExpensePatch = Partial<Omit<ExpenseFields, 'tax_refund'>> & {
  tax_refund?: Partial<NonNullable<ExpenseFields['tax_refund']>> | null
}

export interface ExpenseWriteResult {
  /** null after a delete, and when the new expense was kept for later (`queued`) */
  expense: Expense | null
  changeSetId: string | null
  /** 记一笔 without a network: the key of the expense waiting in the outbox (features/outbox). */
  queued?: string
}

const listPath = (bookId: string) => `/books/${enc(bookId)}/expenses`
const onePath = (bookId: string, id: string) => `${listPath(bookId)}/${enc(id)}`

function clean(filters: ExpenseFilters): Record<string, string> {
  return Object.fromEntries(Object.entries(filters).filter(([, v]) => typeof v === 'string' && v)) as Record<
    string,
    string
  >
}

/**
 * GET /books/{id}/expenses — newest first, every page (`limit=100`, following
 * `next_cursor`); someone else's personal expenses never come back.
 */
export function expensesQuery(bookId: string, filters: ExpenseFilters = {}) {
  const query = clean(filters)
  return queryOptions({
    queryKey: keys.expenses(bookId, query),
    queryFn: ({ signal }): Promise<ListResponse<Expense>> => getAllPages<Expense>(listPath(bookId), { signal, query }),
  })
}

export function useExpenses(bookId: string, filters: ExpenseFilters = {}) {
  return useQuery(expensesQuery(bookId, filters))
}

/** How many expenses the 明细 list loads at a time ("再看更多" loads the next page). */
export const EXPENSE_PAGE_SIZE = 30

/** GET /books/{id}/expenses page by page, following `next_cursor`. */
export function expensePagesQuery(bookId: string, filters: ExpenseFilters = {}) {
  const query = clean(filters)
  return infiniteQueryOptions({
    queryKey: [...keys.expenses(bookId, query), 'pages'] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      getJson<ListResponse<Expense>>(listPath(bookId), {
        signal,
        query: { ...query, cursor: pageParam, limit: EXPENSE_PAGE_SIZE },
      }),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })
}

export function useExpensePages(bookId: string, filters: ExpenseFilters = {}) {
  return useInfiniteQuery(expensePagesQuery(bookId, filters))
}

/** Where GET /books/{id}/expenses.csv lives; the link's href. */
export function expensesCsvUrl(bookId: string): string {
  return `${API_BASE}${listPath(bookId)}.csv`
}

/** GET /books/{id}/expenses.csv as a Blob (the client is JSON-only, so this one is fetched here). */
export async function fetchExpensesCsv(bookId: string): Promise<Blob> {
  let res: Response
  try {
    const url = new URL(expensesCsvUrl(bookId), globalThis.location?.origin ?? 'http://localhost')
    res = await fetch(url.toString(), { credentials: 'same-origin', headers: { Accept: 'text/csv' } })
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  if (!res.ok) {
    const text = await res.text()
    let body: unknown = null
    try {
      body = JSON.parse(text) as unknown
    } catch {
      body = null
    }
    throw parseErrorEnvelope(res.status, body)
  }
  return res.blob()
}

export function fetchExpense(bookId: string, id: string): Promise<Expense> {
  return getJson<Expense>(onePath(bookId, id))
}

/** GET /books/{id}/expenses/{eid} */
export function useExpense(bookId: string, id: string | null) {
  return useQuery({
    queryKey: keys.expense(bookId, id ?? ''),
    queryFn: ({ signal }) => getJson<Expense>(onePath(bookId, id ?? ''), { signal }),
    enabled: Boolean(id),
  })
}

export type ExpenseWrite =
  /** `idempotencyKey`: the same key on a retry returns the first result (api.md 幂等). */
  | { kind: 'create'; body: ExpenseCreate; idempotencyKey?: string }
  | { kind: 'edit'; expense: Expense; patch: ExpensePatch }
  | { kind: 'delete'; expense: Expense }

export async function writeExpense(bookId: string, w: ExpenseWrite): Promise<ExpenseWriteResult> {
  if (w.kind === 'create') {
    const res = await request<Expense>(listPath(bookId), {
      method: 'POST',
      body: w.body,
      idempotencyKey: w.idempotencyKey,
    })
    return { expense: res.data, changeSetId: res.changeSetId }
  }
  const path = onePath(bookId, w.expense.id)
  if (w.kind === 'delete') {
    const res = await request<null>(path, { method: 'DELETE', ifMatch: w.expense.version })
    return { expense: null, changeSetId: res.changeSetId }
  }
  const res = await request<Expense>(path, { method: 'PATCH', ifMatch: w.expense.version, body: w.patch })
  return { expense: res.data, changeSetId: res.changeSetId }
}

/**
 * Put an expense the server answered with in every list that shows it, unless a newer one is there
 * already, and read the ledger again: the sums changed with it.
 */
export function putExpenseInCache(qc: QueryClient, bookId: string, e: Expense): void {
  const put = (x: Expense) => (x.id === e.id && x.version < e.version ? e : x)
  const inList = (l: ListResponse<Expense>) => ({ ...l, items: l.items.map(put) })
  qc.setQueriesData<ListResponse<Expense> | InfiniteData<ListResponse<Expense>>>(
    { queryKey: keys.expenses(bookId).slice(0, -1) },
    (old) => old && ('pages' in old ? { ...old, pages: old.pages.map(inList) } : inList(old)),
  )
  qc.setQueryData<Expense>(keys.expense(bookId, e.id), (old) => old && put(old))
  qc.setQueryData<TaxRefundOverview>(
    keys.taxRefunds(bookId),
    (old) => old && { ...old, groups: old.groups.map((g) => ({ ...g, expenses: g.expenses.map(put) })) },
  )
  void qc.invalidateQueries({ queryKey: keys.ledger(bookId) })
}

/**
 * Every expense write. Balances, settlement, budget and the tax-refund list
 * all depend on expenses, so the whole ledger is refetched; the book overview
 * too (a linked booking may show the expense).
 */
export function useExpenseWrite(
  bookId: string,
  /** Another way to send, e.g. one that keeps a new expense for later without a network (features/outbox). */
  send: (bookId: string, w: ExpenseWrite) => Promise<ExpenseWriteResult> = writeExpense,
) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (w: ExpenseWrite) => send(bookId, w),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.ledger(bookId) })
      void qc.invalidateQueries({ queryKey: keys.bookings(bookId) })
    },
  })
}
