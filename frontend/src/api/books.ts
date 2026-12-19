import { useQuery } from '@tanstack/react-query'
import { getJson } from './client'
import { keys } from './keys'
import type { BookListEntry, BookOverview, DayDetail, InviteState, ListResponse } from './types'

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
