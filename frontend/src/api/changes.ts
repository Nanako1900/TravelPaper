import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { ChangeSet, Id, ListResponse, Timestamp } from './types'

const enc = encodeURIComponent

/**
 * The answer to a revert (contract v0.2): the new change set, or null (and no
 * `X-Change-Set`) when nothing could be reverted, plus one outcome per operation.
 */
export interface RevertOpOutcome {
  op_id: Id
  outcome: 'reverted' | 'skipped'
  /** Why it was skipped. */
  reason: 'changed_since' | null
}

export interface RevertResult {
  change_set: ChangeSet | null
  results: RevertOpOutcome[]
}

export type TrashEntity = 'item' | 'leg' | 'booking' | 'expense' | 'page' | 'attachment'

/** GET /books/{id}/trash item (contract v0.2). */
export interface TrashEntry {
  entity: TrashEntity
  id: Id
  /** The entity's own title; null for things without one, such as legs. */
  title: string | null
  deleted_at: Timestamp
  /** Until when it can be restored. */
  expires_at: Timestamp
  deleted_by_member_id: Id | null
}

const changesPath = (bookId: string) => `/books/${enc(bookId)}/changes`

export interface RevertInput {
  changeSetId: string
  /** Only these operations; omit to revert the whole group. */
  opIds?: string[]
}

async function revertChangeSet(bookId: string, { changeSetId, opIds }: RevertInput) {
  const res = await request<RevertResult>(`${changesPath(bookId)}/${enc(changeSetId)}/revert`, {
    method: 'POST',
    body: opIds ? { op_ids: opIds } : {},
  })
  return { ...res.data, changeSetId: res.changeSetId }
}

/**
 * POST /books/{id}/changes/{cs}/revert — the "撤回" behind every undo toast.
 * Reverting is itself a new change set; everything in the book is refetched.
 */
export function useRevertChangeSet(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (changeSetId: string) => revertChangeSet(bookId, { changeSetId }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}

/** Revert a whole group or some of its operations, keeping the per-operation outcome. */
export function useRevertOps(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: RevertInput) => revertChangeSet(bookId, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}

export const CHANGE_PAGE_SIZE = 20

/** GET /books/{id}/changes — newest first, page by page with the cursor. */
export function useChangeFeed(bookId: string) {
  return useInfiniteQuery({
    queryKey: keys.changeFeed(bookId),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      getJson<ListResponse<ChangeSet>>(changesPath(bookId), {
        signal,
        query: { cursor: pageParam, limit: CHANGE_PAGE_SIZE },
      }),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })
}

/** Groups held for confirmation. ASSUMPTION: the list accepts `?status=held`. */
export function useHeldChanges(bookId: string) {
  return useQuery({
    queryKey: keys.heldChanges(bookId),
    queryFn: ({ signal }) =>
      getJson<ListResponse<ChangeSet>>(changesPath(bookId), { signal, query: { status: 'held', limit: 100 } }),
  })
}

/** GET /books/{id}/changes/{cs} — every operation of one group. */
export function useChangeSet(bookId: string, changeSetId: string, enabled: boolean) {
  return useQuery({
    queryKey: keys.changeSet(bookId, changeSetId),
    queryFn: ({ signal }) => getJson<ChangeSet>(`${changesPath(bookId)}/${enc(changeSetId)}`, { signal }),
    enabled,
  })
}

export type HeldDecision = 'confirm' | 'discard'

/** POST …/confirm or …/discard. Only the person whose AI made the group; never an AI (human_only). */
export function useDecideHeld(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ changeSetId, decision }: { changeSetId: string; decision: HeldDecision }) => {
      const res = await request<ChangeSet>(`${changesPath(bookId)}/${enc(changeSetId)}/${decision}`, {
        method: 'POST',
        body: {},
      })
      return { changeSet: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}

/** GET /books/{id}/trash — deleted in the last 30 days. */
export function useTrash(bookId: string) {
  return useQuery({
    queryKey: keys.trash(bookId),
    queryFn: ({ signal }) => getJson<ListResponse<TrashEntry>>(`/books/${enc(bookId)}/trash`, { signal }),
  })
}

/** POST /books/{id}/trash/{entity}/{id}/restore */
export function useRestoreFromTrash(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (entry: TrashEntry) => {
      const res = await request<unknown>(`/books/${enc(bookId)}/trash/${enc(entry.entity)}/${enc(entry.id)}/restore`, {
        method: 'POST',
        body: {},
      })
      return { changeSetId: res.changeSetId }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}
