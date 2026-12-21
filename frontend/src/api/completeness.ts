import { useQuery } from '@tanstack/react-query'
import { getJson } from './client'
import { keys } from './keys'
import type { components } from './schema.gen'

type S = components['schemas']

/** One thing a day still lacks: a code and the ids it is about (openapi CompletenessIssue). */
export type CompletenessIssue = S['CompletenessIssue']
export type CompletenessCode = CompletenessIssue['code']
/** GET /books/{id}/completeness — the same check as the AI's check_book. */
export type BookCompleteness = S['BookCompleteness']

/**
 * What one day still lacks. Read-only; every write in the book invalidates it
 * (its key is under `keys.book`). Not kept on the device: it is a hint, and
 * offline it is simply not shown.
 */
export function useDayCompleteness(bookId: string, date: string) {
  return useQuery({
    queryKey: keys.completeness(bookId, date),
    queryFn: ({ signal }) =>
      getJson<BookCompleteness>(`/books/${encodeURIComponent(bookId)}/completeness?date=${encodeURIComponent(date)}`, {
        signal,
      }),
    select: (data) => data.days.find((d) => d.date === date)?.issues ?? [],
  })
}
