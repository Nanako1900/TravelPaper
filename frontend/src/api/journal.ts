import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import type { DayJournal } from './book.types'
import { getJson, request } from './client'
import { keys } from './keys'
import type { Journal } from './types'

const enc = encodeURIComponent
const journalPath = (bookId: string, date: string) => `/books/${enc(bookId)}/journal/${enc(date)}`

export function journalQuery(bookId: string, date: string) {
  return {
    queryKey: keys.journal(bookId, date),
    queryFn: ({ signal }: { signal?: AbortSignal }) => getJson<DayJournal>(journalPath(bookId, date), { signal }),
  }
}

/** GET /books/{id}/journal/{date} — everyone's entry for that day. */
export function useDayJournal(bookId: string, date: string) {
  return useQuery(journalQuery(bookId, date))
}

/** Every day's journal for the reader, one request per day (the contract has no whole-book list). */
export function useDayJournals(bookId: string, dates: string[], enabled = true) {
  return useQueries({ queries: dates.map((d) => ({ ...journalQuery(bookId, d), enabled })) })
}

export interface JournalWrite {
  date: string
  /** My entry as I last saw it; null when I have not written that day yet (no If-Match then). */
  mine: Journal | null
  /** null removes my entry. */
  body_md: string | null
}

export interface JournalWriteResult {
  journal: DayJournal
  changeSetId: string | null
}

/** PUT /books/{id}/journal/{date} — writes only my own entry. */
export async function putJournal(bookId: string, w: JournalWrite): Promise<JournalWriteResult> {
  const res = await request<DayJournal>(journalPath(bookId, w.date), {
    method: 'PUT',
    body: { body_md: w.body_md },
    ifMatch: w.mine?.version,
  })
  return { journal: res.data, changeSetId: res.changeSetId }
}

export function usePutJournal(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (w: JournalWrite) => putJournal(bookId, w),
    onSuccess: ({ journal }) => qc.setQueryData(keys.journal(bookId, journal.date), journal),
  })
}
