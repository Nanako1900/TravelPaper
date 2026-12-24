import { queryOptions, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useMemo } from 'react'
import { getAllPages, getJson, request } from './client'
import { keys } from './keys'
import type {
  Book,
  BookListEntry,
  BookOverview,
  Currency,
  DateString,
  DayDetail,
  InviteState,
  ListResponse,
  Member,
} from './types'

const enc = encodeURIComponent

/** GET /books — every page (`limit=100`, following `next_cursor`). */
export const booksQuery = () =>
  queryOptions({
    queryKey: keys.books,
    queryFn: ({ signal }): Promise<ListResponse<BookListEntry>> => getAllPages<BookListEntry>('/books', { signal }),
  })

export function useBooks(enabled = true) {
  return useQuery({ ...booksQuery(), enabled })
}

/**
 * Read the list again now, for a caller that has to wait for it. One try, unlike
 * a refetch: without a network that keeps trying and never says it failed.
 * Of several reads at once, the one that began last wins, whenever they answer.
 */
export async function readBooksAgain(qc: QueryClient): Promise<BookListEntry[]> {
  const { queryKey } = booksQuery()
  const list = { queryKey, exact: true }
  const interrupted = qc.getQueryState(queryKey)?.fetchStatus !== 'idle'
  // Any other read that answers after this began later.
  await qc.cancelQueries(list)
  const began = Date.now()
  try {
    const fresh = await getAllPages<BookListEntry>('/books')
    const now = qc.getQueryState(queryKey)
    if (now?.data && now.dataUpdatedAt > began) return now.data.items
    qc.setQueryData(queryKey, fresh, { updatedAt: began })
    // Out of date meanwhile (a book was opened): that still holds, the next page to show the list reads it again.
    if (now?.isInvalidated) void qc.invalidateQueries({ ...list, refetchType: 'none' })
    return fresh.items
  } catch (err) {
    // Nobody else would read it again: the page may still be waiting for its first list.
    if (interrupted) void qc.invalidateQueries(list)
    throw err
  }
}

/** GET /books/{id} — the overview every in-book page shares. */
export const bookQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.book(bookId),
    queryFn: ({ signal }) => getJson<BookOverview>(`/books/${enc(bookId)}`, { signal }),
  })

export function useBook(bookId: string) {
  return useQuery(bookQuery(bookId))
}

/**
 * GET /books/{id}/members — every member in join order, including those who
 * left or were removed. The overview (`useBook`) lists active members only,
 * so pages that name a past member (a split, a transfer, 已退出) read this.
 */
export const membersQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.members(bookId),
    queryFn: ({ signal }): Promise<ListResponse<Member>> =>
      getAllPages<Member>(`/books/${enc(bookId)}/members`, { signal }),
  })

export function useMembers(bookId: string) {
  return useQuery(membersQuery(bookId))
}

/** Active members from the overview plus the past ones from GET /members, for naming people. */
export function withPastMembers(active: Member[], all: Member[] | undefined): Member[] {
  if (!all) return active
  const known = new Set(active.map((m) => m.id))
  return [...active, ...all.filter((m) => !known.has(m.id))]
}

/**
 * Everyone a page may have to name: the overview's active members plus the
 * past ones from GET /members (the overview drops whoever left or was
 * removed). Pass the overview's `members`; until GET /members answers this is
 * just those. Lists that offer a choice still filter `status === 'active'`.
 */
export function useNamedMembers(bookId: string, active: Member[] | undefined): Member[] {
  const all = useMembers(bookId).data?.items
  return useMemo(() => withPastMembers(active ?? [], all), [active, all])
}

/** GET /books/{id}/days/{date} */
export function useDay(bookId: string, date: string | undefined) {
  return useQuery({
    queryKey: keys.day(bookId, date ?? ''),
    queryFn: ({ signal }) => getJson<DayDetail>(`/books/${enc(bookId)}/days/${enc(date ?? '')}`, { signal }),
    enabled: Boolean(date),
  })
}

/** GET /books/{id}/invite */
export function useInvite(bookId: string, enabled: boolean) {
  return useQuery({
    queryKey: keys.invite(bookId),
    queryFn: ({ signal }) => getJson<InviteState>(`/books/${enc(bookId)}/invite`, { signal }),
    enabled,
  })
}

/**
 * POST /books body; `member_names` brings the companions' names along (api.md).
 */
export interface CreateBookInput {
  title: string
  start_date: DateString
  end_date: DateString
  timezone: string
  local_currency: Currency
  settle_currency: Currency
  member_names: string[]
}

/** 201 with the created Book (api.md), the viewer's `me` already set. */
export interface CreateBookResult {
  book: Book
  changeSetId: string | null
}

export async function createBook(input: CreateBookInput): Promise<CreateBookResult> {
  const res = await request<Book>('/books', { method: 'POST', body: input })
  return { book: res.data, changeSetId: res.changeSetId }
}

export function useCreateBook() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: createBook,
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.books }),
  })
}
