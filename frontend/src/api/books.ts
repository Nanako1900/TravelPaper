import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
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
} from './types'

const enc = encodeURIComponent

/** GET /books */
export function useBooks(enabled = true) {
  return useQuery({
    queryKey: keys.books,
    queryFn: ({ signal }) => getJson<ListResponse<BookListEntry>>('/books', { signal }),
    enabled,
  })
}

/** GET /books/{id} — the overview every in-book page shares. */
export function useBook(bookId: string) {
  return useQuery({
    queryKey: keys.book(bookId),
    queryFn: ({ signal }) => getJson<BookOverview>(`/books/${enc(bookId)}`, { signal }),
  })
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
 * POST /books body. ASSUMPTION: api.md says "可以同时带上同行人的名字" without
 * naming the field; `member_names` until openapi.yaml lands.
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

/** ASSUMPTION: 201 with the created Book (viewer's `me` already set). */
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
