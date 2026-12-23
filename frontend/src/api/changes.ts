import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getAllPages, getJson, request } from './client'
import { keys } from './keys'
import type { SkippedOp } from './history.types'
import type { ChangeSet, ListResponse, RevertResult, TrashEntry } from './types'

const enc = encodeURIComponent

const changesPath = (bookId: string) => `/books/${enc(bookId)}/changes`

export interface RevertInput {
  changeSetId: string
  /** Only these operations; omit to revert the whole group. */
  opIds?: string[]
}

/** A revert's answer, plus the `X-Change-Set` header (null when nothing was reverted). */
export type RevertDone = RevertResult & { changeSetId: string | null }

async function revertChangeSet(bookId: string, { changeSetId, opIds }: RevertInput): Promise<RevertDone> {
  const res = await request<RevertResult>(`${changesPath(bookId)}/${enc(changeSetId)}/revert`, {
    method: 'POST',
    body: opIds ? { op_ids: opIds } : {},
  })
  return { ...res.data, changeSetId: res.changeSetId }
}

/**
 * POST /books/{id}/changes/{cs}/revert — the "撤回" behind every undo toast.
 * Reverting is itself a new change set; everything in the book is refetched.
 * Word the outcome with `revertMessage` (features/changes): some or all
 * operations may come back skipped.
 */
export function useRevertChangeSet(bookId: string) {
  const qc = useQueryClient()
  return useMutation<RevertDone, Error, string>({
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

/** GET /books/{id}/changes — newest first, page by page; each set carries its first 20 ops. */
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

/** Groups held for confirmation (`?status=held`, api.md), every page. */
export function useHeldChanges(bookId: string) {
  return useQuery({
    queryKey: keys.heldChanges(bookId),
    queryFn: ({ signal }): Promise<ListResponse<ChangeSet>> =>
      getAllPages<ChangeSet>(changesPath(bookId), { signal, query: { status: 'held' } }),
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

/**
 * POST …/confirm or …/discard. Only the person whose AI made the group; never an AI (human_only).
 * `onDone` runs before the refetch: the group leaves the held list with it, and callbacks passed to
 * `mutate` are dropped once the component that called it is gone.
 */
export function useDecideHeld(bookId: string, onDone: () => void) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ changeSetId, decision }: { changeSetId: string; decision: HeldDecision }) => {
      const res = await request<ChangeSet>(`${changesPath(bookId)}/${enc(changeSetId)}/${decision}`, {
        method: 'POST',
        body: {},
      })
      return { changeSet: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => {
      onDone()
      return qc.invalidateQueries({ queryKey: keys.book(bookId) })
    },
  })
}

/** GET /books/{id}/trash — deleted in the last 30 days, every page (`limit=100`). */
export function useTrash(bookId: string) {
  return useQuery({
    queryKey: keys.trash(bookId),
    queryFn: ({ signal }): Promise<ListResponse<TrashEntry>> =>
      getAllPages<TrashEntry>(`/books/${enc(bookId)}/trash`, { signal }),
  })
}

/**
 * POST /books/{id}/trash/{trash_id}/restore. `entry.id` is this one deletion,
 * not the thing's id, so an old page cannot restore a later deletion of it.
 */
export function useRestoreFromTrash(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (entry: TrashEntry) => {
      const res = await request<unknown>(`/books/${enc(bookId)}/trash/${enc(entry.id)}/restore`, {
        method: 'POST',
        body: {},
      })
      return { changeSetId: res.changeSetId }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}

/**
 * POST …/confirm's answer: the same group with its new status. `skipped` is
 * there only when some operations could not take effect (`changed_since`:
 * someone changed that content after the AI read it; `settled`: a restore
 * that touches a settled ledger). The group then holds only the applied
 * operations, so `op_count` is how many took effect; when none did, it is
 * `discarded` and keeps every proposed operation.
 */
export type ConfirmedChangeSet = ChangeSet & { skipped?: SkippedOp[] }

/** How many operations of a confirmed group took effect. */
export const appliedCount = (cs: ConfirmedChangeSet): number => (cs.status === 'discarded' ? 0 : cs.op_count)

/**
 * POST …/confirm (milestone 3): the held group takes effect operation by
 * operation, each with a version check. Only the person whose AI made the
 * group, on the web; anyone else gets 403 `forbidden`. `onDone` runs before
 * the refetch, as in `useDecideHeld`.
 */
export function useConfirmHeld(bookId: string, onDone: (res: ConfirmedChangeSet) => void) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (changeSetId: string) => {
      const res = await request<ConfirmedChangeSet>(`${changesPath(bookId)}/${enc(changeSetId)}/confirm`, {
        method: 'POST',
        body: {},
      })
      return { ...res.data, changeSetId: res.changeSetId }
    },
    onSuccess: (res) => {
      onDone(res)
      return qc.invalidateQueries({ queryKey: keys.book(bookId) })
    },
  })
}
