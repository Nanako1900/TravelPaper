import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import type { CompareResult, CreateSnapshotBody, RestoreResult, RestoreScope, SnapshotEntry } from './history.types'
import { keys } from './keys'
import type { ListResponse } from './types'

const enc = encodeURIComponent
const book = (bookId: string) => `/books/${enc(bookId)}`

/** GET /books/{id}/snapshots — newest first. */
export function useSnapshots(bookId: string) {
  return useQuery({
    queryKey: keys.snapshots(bookId),
    queryFn: ({ signal }) => getJson<ListResponse<SnapshotEntry>>(`${book(bookId)}/snapshots`, { signal }),
  })
}

export interface CompareQuery {
  /** A snapshot id; omit for the 定稿 (or the earliest version). */
  from?: string
  /** A snapshot id or `now`. */
  to: string
  viaAiOnly: boolean
}

/** GET /books/{id}/compare */
export function useCompare(bookId: string, q: CompareQuery, enabled = true) {
  const params: Record<string, string> = { to: q.to }
  if (q.from) params.from = q.from
  if (q.viaAiOnly) params.via_ai_only = 'true'
  return useQuery({
    queryKey: keys.compare(bookId, params),
    queryFn: ({ signal }) => getJson<CompareResult>(`${book(bookId)}/compare`, { signal, query: params }),
    enabled,
  })
}

const invalidateBook = (qc: ReturnType<typeof useQueryClient>, bookId: string) =>
  qc.invalidateQueries({ queryKey: keys.book(bookId) })

/** POST /books/{id}/snapshots — 存一版 (and, from the web, make it the 定稿). */
export function useCreateSnapshot(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (body: CreateSnapshotBody) =>
      (await request<SnapshotEntry>(`${book(bookId)}/snapshots`, { method: 'POST', body })).data,
    onSuccess: () => invalidateBook(qc, bookId),
  })
}

/** POST /books/{id}/snapshots/{s}/set-final — only a person on the web, never an AI. */
export function useSetFinal(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (snapshotId: string) =>
      (
        await request<SnapshotEntry>(`${book(bookId)}/snapshots/${enc(snapshotId)}/set-final`, {
          method: 'POST',
          body: {},
        })
      ).data,
    onSuccess: () => invalidateBook(qc, bookId),
  })
}

export type RestoreDone = RestoreResult & { changeSetId: string | null }

export interface RestoreEntriesInput {
  from: string
  /** The differences to put back, each with the version the user saw now (`now_version`). */
  entries: { id: string; version: number | null }[]
}

/** POST /books/{id}/compare/restore — one difference or a group of them. Undo by reverting `changeSetId`. */
export function useRestoreEntries(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (body: RestoreEntriesInput): Promise<RestoreDone> => {
      const res = await request<RestoreResult>(`${book(bookId)}/compare/restore`, { method: 'POST', body })
      return { ...res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => invalidateBook(qc, bookId),
  })
}

/** POST /books/{id}/snapshots/{s}/restore — 整版恢复 in the chosen scopes. Web only; a snapshot of now is saved first. */
export function useRestoreSnapshot(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({
      snapshotId,
      scopes,
    }: {
      snapshotId: string
      scopes: RestoreScope[]
    }): Promise<RestoreDone> => {
      const res = await request<RestoreResult>(`${book(bookId)}/snapshots/${enc(snapshotId)}/restore`, {
        method: 'POST',
        body: { scopes },
      })
      return { ...res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => invalidateBook(qc, bookId),
  })
}
