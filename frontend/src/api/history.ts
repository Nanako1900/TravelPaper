import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getAllPages, getJson, request } from './client'
import type {
  CompareEntry,
  CompareResult,
  CreateSnapshotBody,
  RestoreDifferenceBody,
  RestoreResult,
  RestoreScope,
  SetFinalBody,
  SnapshotEntry,
} from './history.types'
import { keys } from './keys'

const enc = encodeURIComponent
const book = (bookId: string) => `/books/${enc(bookId)}`

/** GET /books/{id}/snapshots — every version, newest first (follows the cursor). */
export function useSnapshots(bookId: string) {
  return useQuery({
    queryKey: keys.snapshots(bookId),
    queryFn: ({ signal }) => getAllPages<SnapshotEntry>(`${book(bookId)}/snapshots`, { signal }),
  })
}

export interface CompareQuery {
  /** A snapshot id (the server requires one). */
  from: string
  /** A snapshot id or `now`. */
  to: string
  viaAiOnly: boolean
}

/** GET /books/{id}/compare */
export function useCompare(bookId: string, q: CompareQuery, enabled = true) {
  const params: Record<string, string> = { from: q.from, to: q.to }
  if (q.viaAiOnly) params.via_ai_only = 'true'
  return useQuery({
    queryKey: keys.compare(bookId, params),
    queryFn: ({ signal }) => getJson<CompareResult>(`${book(bookId)}/compare`, { signal, query: params }),
    enabled: enabled && Boolean(q.from),
  })
}

const invalidateBook = (qc: ReturnType<typeof useQueryClient>, bookId: string) =>
  qc.invalidateQueries({ queryKey: keys.book(bookId) })

/** POST /books/{id}/snapshots — 存一版 with a name; `final: true` makes it the 定稿 in the same change set. */
export function useCreateSnapshot(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (body: CreateSnapshotBody) => {
      const res = await request<SnapshotEntry>(`${book(bookId)}/snapshots`, { method: 'POST', body })
      return { snapshot: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => invalidateBook(qc, bookId),
  })
}

export interface SetFinalInput {
  snapshotId: string
  /** Required when the source has no name (an automatic snapshot); the new 定稿 carries it. */
  name?: string
}

/**
 * POST /books/{id}/snapshots/{s}/set-final — only a person on the web, never
 * an AI. The server copies the source into a new snapshot of kind `final`.
 */
export function useSetFinal(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ snapshotId, name }: SetFinalInput) => {
      const body: SetFinalBody = name ? { name } : {}
      return (
        await request<SnapshotEntry>(`${book(bookId)}/snapshots/${enc(snapshotId)}/set-final`, {
          method: 'POST',
          body,
        })
      ).data
    },
    onSuccess: () => invalidateBook(qc, bookId),
  })
}

/** A restore's answer, plus the `X-Change-Set` header (null when nothing was restored). */
export type RestoreDone = RestoreResult & { changeSetId: string | null }

/** Restore one difference as the snapshot `from` had it, or every change of one change set. */
export type RestoreTarget = { from: string; entry: CompareEntry } | { changeSetId: string }

/** The body for one difference: a day by its date, anything else by its id. */
export function restoreBody(from: string, entry: CompareEntry): RestoreDifferenceBody | null {
  if (entry.entity === 'day') return entry.date ? { from, entity: 'day', date: entry.date } : null
  return entry.entity_id ? { from, entity: entry.entity, entity_id: entry.entity_id } : null
}

/**
 * POST /books/{id}/compare/restore — one request per difference, with the
 * version seen now as If-Match ("0" when the thing is gone now); or a whole
 * change set by `change_set_id`, without If-Match. Undo by reverting `changeSetId`.
 */
export function useRestoreDifference(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (target: RestoreTarget): Promise<RestoreDone> => {
      const path = `${book(bookId)}/compare/restore`
      if ('changeSetId' in target) {
        const res = await request<RestoreResult>(path, { method: 'POST', body: { change_set_id: target.changeSetId } })
        return { ...res.data, changeSetId: res.changeSetId }
      }
      const body = restoreBody(target.from, target.entry)
      if (!body) throw new Error('restore target without an id or a date')
      const res = await request<RestoreResult>(path, { method: 'POST', body, ifMatch: target.entry.version })
      return { ...res.data, changeSetId: res.changeSetId }
    },
    // A 409 means the thing changed meanwhile: refetch so the comparison shows its new version.
    onSettled: () => invalidateBook(qc, bookId),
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
