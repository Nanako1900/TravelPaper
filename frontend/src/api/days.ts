import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { DayDetail, DaySummary } from './types'

const enc = encodeURIComponent

function dayPath(bookId: string, date: string): string {
  return `/books/${enc(bookId)}/days/${enc(date)}`
}

/** Same key and URL as `useDay` in books.ts, so both share one cache entry. */
export function dayQuery(bookId: string, date: string) {
  return {
    queryKey: keys.day(bookId, date),
    queryFn: ({ signal }: { signal?: AbortSignal }) => getJson<DayDetail>(dayPath(bookId, date), { signal }),
  }
}

export function useItineraryDay(bookId: string, date: string, enabled = true) {
  return useQuery({ ...dayQuery(bookId, date), enabled })
}

/** Load a day once (cached), e.g. to find the last item before moving one there. */
export function fetchItineraryDay(qc: QueryClient, bookId: string, date: string): Promise<DayDetail> {
  return qc.fetchQuery(dayQuery(bookId, date))
}

export interface DayPatch {
  city?: string | null
  title?: string | null
}

export interface DayWriteResult {
  day: DaySummary
  changeSetId: string | null
}

/** PATCH /books/{id}/days/{date} with If-Match = the day version the user saw. */
export async function patchDay(bookId: string, day: DaySummary, patch: DayPatch): Promise<DayWriteResult> {
  const res = await request<DaySummary>(dayPath(bookId, day.date), {
    method: 'PATCH',
    body: patch,
    ifMatch: day.version,
  })
  return { day: res.data, changeSetId: res.changeSetId }
}

/** Put a day the server answered with in the cache, unless a newer one is there already. */
export function putDayInCache(qc: QueryClient, bookId: string, day: DaySummary): void {
  qc.setQueryData<DayDetail>(keys.day(bookId, day.date), (old) =>
    old && old.day.version < day.version ? { ...old, day } : old,
  )
}

export function usePatchDay(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ day, patch }: { day: DaySummary; patch: DayPatch }) => patchDay(bookId, day, patch),
    onSuccess: ({ day }) => {
      putDayInCache(qc, bookId, day)
      // The overview carries every day's city and title.
      void qc.invalidateQueries({ queryKey: keys.book(bookId), exact: true })
    },
  })
}
