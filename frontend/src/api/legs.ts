import { useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { request } from './client'
import { dayQuery } from './days'
import { ApiError, isApiError } from './errors'
import { keys } from './keys'
import type { DateString, DayDetail, Id, Leg } from './types'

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

/** On one day, the two ends say which leg it is; its id changes when it is deleted and added again. */
const sameEnds = (a: Pick<Leg, 'from_item_id' | 'to_item_id'>, b: typeof a) =>
  a.from_item_id === b.from_item_id && a.to_item_id === b.to_item_id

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
  }).catch(async (err: unknown) => {
    throw existing ? err : await asConflict(bookId, body, err)
  })
  return { leg: res.data, changeSetId: res.changeSetId }
}

/**
 * I sent a new leg, but there is one by now: openapi `IfMatchExistingLeg`
 * answers 400 on `If-Match`, without the leg. Read it, and make this the
 * version conflict it is. Any other error stays as it was.
 */
async function asConflict(bookId: string, body: LegUpsert, err: unknown): Promise<unknown> {
  if (!isApiError(err) || err.code !== 'invalid_request' || !err.details.fields?.includes('If-Match')) return err
  const day = await dayQuery(bookId, body.date).queryFn({})
  const current = day.legs.find((l) => sameEnds(l, body))
  return current ? new ApiError(409, 'version_conflict', 'leg already exists', { current }) : err
}

/** Put a leg the server answered with in its day, unless a newer one is there already. */
export function putLegInCache(qc: QueryClient, bookId: string, leg: Leg): void {
  const isNewer = (old: Leg) =>
    old.id === leg.id ? old.version < leg.version : Date.parse(old.updated_at) < Date.parse(leg.updated_at)
  qc.setQueryData<DayDetail>(keys.day(bookId, leg.date), (day) => {
    if (!day) return day
    const old = day.legs.find((l) => sameEnds(l, leg))
    if (!old) return { ...day, legs: [...day.legs, leg] }
    return isNewer(old) ? { ...day, legs: day.legs.map((l) => (l === old ? leg : l)) } : day
  })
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
