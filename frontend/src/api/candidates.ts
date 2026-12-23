import { useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from './client'
import { isApiError } from './errors'
import { putItemInCache } from './items'
import { keys } from './keys'
import type { Candidate, DayDetail, Id, Item } from './types'

const enc = encodeURIComponent
const choicePath = (bookId: string, itemId: string) => `/books/${enc(bookId)}/items/${enc(itemId)}/choice`

export interface ChoiceResult {
  item: Item
  changeSetId: string | null
}

/**
 * PUT …/items/{id}/choice — 定下 one candidate, or 改选 another. Checked
 * against the item's version (If-Match); answers with the whole item, which
 * now carries the candidate's name, place, estimate, links, note and 配图.
 */
export async function chooseCandidate(bookId: string, item: Item, candidateId: Id): Promise<ChoiceResult> {
  const res = await request<Item>(choicePath(bookId, item.id), {
    method: 'PUT',
    body: { candidate_id: candidateId },
    ifMatch: item.version,
  })
  return { item: res.data, changeSetId: res.changeSetId }
}

/** DELETE …/items/{id}/choice — 撤回决定: back to the placeholder, the options and their order kept. */
export async function cancelChoice(bookId: string, item: Item): Promise<ChoiceResult> {
  const res = await request<Item>(choicePath(bookId, item.id), { method: 'DELETE', ifMatch: item.version })
  return { item: res.data, changeSetId: res.changeSetId }
}

/**
 * What the item looks like right after a choice, before the server answers:
 * the chosen option's words on the item, so the timeline and detail change at
 * once. The server's answer replaces it; a failure puts the old item back.
 */
export function optimisticChoice(item: Item, candidate: Candidate | null): Item {
  if (!candidate) return { ...item, undecided: true, chosen_candidate_id: null }
  return {
    ...item,
    title: candidate.name,
    place: candidate.place,
    estimate: candidate.estimate,
    estimate_per_person: candidate.estimate_per_person,
    links: candidate.links,
    note: candidate.note,
    undecided: false,
    chosen_candidate_id: candidate.id,
  }
}

export type ChoiceVars = { item: Item; candidate: Candidate | null }

/**
 * 定下 / 改选 (a candidate) or 撤回决定 (null), drawn at once in the day's
 * cache and put back when the server says no. A version conflict leaves the
 * server's current item in the cache (from `details.current`), so the person
 * sees what changed before deciding again.
 */
export function useChoice(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ item, candidate }: ChoiceVars) =>
      candidate ? chooseCandidate(bookId, item, candidate.id) : cancelChoice(bookId, item),
    onMutate: async ({ item, candidate }: ChoiceVars) => {
      const key = keys.day(bookId, item.date)
      await qc.cancelQueries({ queryKey: key })
      const before = qc.getQueryData<DayDetail>(key)
      // Not putItemInCache: this is not a newer version, only what the item is about to look like.
      const drawn = optimisticChoice(item, candidate)
      if (before) qc.setQueryData(key, { ...before, items: before.items.map((i) => (i.id === item.id ? drawn : i)) })
      return { before }
    },
    onError: (err, { item }, ctx) => {
      if (ctx?.before) qc.setQueryData(keys.day(bookId, item.date), ctx.before)
      const current = isApiError(err) ? (err.details.current as Item | undefined) : undefined
      if (current?.id === item.id) putItemInCache(qc, bookId, current)
    },
    onSuccess: ({ item }) => putItemInCache(qc, bookId, item),
    // Bookings, completeness, 提醒 and the overview change with a choice.
    onSettled: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: keys.book(bookId) }),
        qc.invalidateQueries({ queryKey: keys.attention }),
      ]),
  })
}
