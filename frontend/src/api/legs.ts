import { useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from './client'
import { keys } from './keys'
import type { DateString, Id, Leg } from './types'

const enc = encodeURIComponent

/**
 * PUT /books/{id}/legs body: the two ends identify the leg (null = that night's stay).
 * On an existing leg, a field left out keeps its stored value; `mode` is always needed.
 */
export interface LegUpsert {
  date: DateString
  from_item_id: Id | null
  to_item_id: Id | null
  mode: Leg['mode']
  /** Line, flight or train name; null clears it. */
  line?: string | null
  minutes?: number | null
  cost?: Leg['cost']
  cost_per_person?: boolean
  note?: string | null
}

export interface LegWriteResult {
  leg: Leg
  changeSetId: string | null
}

/**
 * PUT /books/{id}/legs — "有就改，没有就加". When the user edited an existing
 * leg we send its id (`leg_id`) and its version as If-Match, so a concurrent
 * edit is not overwritten and a leg deleted and made again on the same two
 * ends is not mistaken for an older one (openapi `LegUpsert.leg_id`: without
 * it, a version that several past legs share is a 409).
 */
export async function upsertLeg(bookId: string, body: LegUpsert, existing: Leg | null): Promise<LegWriteResult> {
  const res = await request<Leg>(`/books/${enc(bookId)}/legs`, {
    method: 'PUT',
    body: existing ? { leg_id: existing.id, ...body } : body,
    ifMatch: existing?.version,
  })
  return { leg: res.data, changeSetId: res.changeSetId }
}

export async function deleteLeg(bookId: string, leg: Leg): Promise<{ changeSetId: string | null }> {
  const res = await request<null>(`/books/${enc(bookId)}/legs/${enc(leg.id)}`, {
    method: 'DELETE',
    ifMatch: leg.version,
  })
  return { changeSetId: res.changeSetId }
}

function useRefreshDay(bookId: string) {
  const qc = useQueryClient()
  return (date: DateString) => qc.invalidateQueries({ queryKey: keys.day(bookId, date) })
}

export function useUpsertLeg(bookId: string) {
  const refresh = useRefreshDay(bookId)
  return useMutation({
    mutationFn: ({ body, existing }: { body: LegUpsert; existing: Leg | null }) => upsertLeg(bookId, body, existing),
    onSuccess: ({ leg }) => refresh(leg.date),
  })
}

export function useDeleteLeg(bookId: string) {
  const refresh = useRefreshDay(bookId)
  return useMutation({
    mutationFn: (leg: Leg) => deleteLeg(bookId, leg),
    onSuccess: (_r, leg) => refresh(leg.date),
  })
}
