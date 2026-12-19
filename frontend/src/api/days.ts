import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { DayDetail, DaySummary, Id } from './types'

const enc = encodeURIComponent

/**
 * ASSUMPTION (contract decision, not yet in types.ts): a Day has a `version`
 * (0 until first edited) sent as If-Match on PATCH, and, like every entity,
 * an optional `updated_by_member_id`. Replace with the generated type.
 */
export interface VersionedDay extends DaySummary {
  version?: number
  updated_by_member_id?: Id | null
}

/** GET /books/{id}/days/{date}, with the day's version. */
export interface ItineraryDay extends Omit<DayDetail, 'day'> {
  day: VersionedDay
}

function dayPath(bookId: string, date: string): string {
  return `/books/${enc(bookId)}/days/${enc(date)}`
}

/** Same key and URL as `useDay` in books.ts, so both share one cache entry. */
export function dayQuery(bookId: string, date: string) {
  return {
    queryKey: keys.day(bookId, date),
    queryFn: ({ signal }: { signal?: AbortSignal }) => getJson<ItineraryDay>(dayPath(bookId, date), { signal }),
  }
}

export function useItineraryDay(bookId: string, date: string, enabled = true) {
  return useQuery({ ...dayQuery(bookId, date), enabled })
}

/** Load a day once (cached), e.g. to find the last item before moving one there. */
export function fetchItineraryDay(qc: QueryClient, bookId: string, date: string): Promise<ItineraryDay> {
  return qc.fetchQuery(dayQuery(bookId, date))
}

export interface DayPatch {
  city?: string | null
  title?: string | null
}

export interface DayWriteResult {
  day: VersionedDay
  changeSetId: string | null
}

/** PATCH /books/{id}/days/{date} with If-Match = the day version the user saw. */
export async function patchDay(bookId: string, day: VersionedDay, patch: DayPatch): Promise<DayWriteResult> {
  const res = await request<VersionedDay>(dayPath(bookId, day.date), {
    method: 'PATCH',
    body: patch,
    ifMatch: day.version ?? 0,
  })
  return { day: res.data, changeSetId: res.changeSetId }
}

export function putDayInCache(qc: QueryClient, bookId: string, day: VersionedDay): void {
  qc.setQueryData<ItineraryDay>(keys.day(bookId, day.date), (old) => (old ? { ...old, day } : old))
}

export function usePatchDay(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ day, patch }: { day: VersionedDay; patch: DayPatch }) => patchDay(bookId, day, patch),
    onSuccess: ({ day }) => {
      putDayInCache(qc, bookId, day)
      // The overview carries every day's city and title.
      void qc.invalidateQueries({ queryKey: keys.book(bookId), exact: true })
    },
  })
}
