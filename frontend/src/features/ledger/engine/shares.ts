import type { Expense, Id, Member, Payer, Split } from '@/api/types'
import { allocate } from './allocate'

/** What the money rules need to know about a member: who, and the join order that settles remainders. */
export type OrderedMember = Pick<Member, 'id' | 'order'>

/** Member ids in join order (unknown ids last, by id), so remainders always land the same way. */
export function inJoinOrder(ids: readonly Id[], members: readonly OrderedMember[]): Id[] {
  const order = new Map(members.map((m) => [m.id, m.order]))
  return [...new Set(ids)].sort((a, b) => {
    const oa = order.get(a) ?? Number.MAX_SAFE_INTEGER
    const ob = order.get(b) ?? Number.MAX_SAFE_INTEGER
    return oa !== ob ? oa - ob : a.localeCompare(b)
  })
}

/**
 * Each member's weight in a split. `equal` and `subset`: 1 each of the
 * listed members (an `equal` split with no parts means every member given).
 * `shares`: the shares. `exact`: the typed amounts, in the original currency.
 * `personal`: the payer alone.
 */
export function splitWeights(split: Split, payers: readonly Payer[], everyone: readonly Id[]): Map<Id, number> {
  const w = new Map<Id, number>()
  switch (split.mode) {
    case 'equal':
      for (const id of split.parts.length > 0 ? split.parts.map((p) => p.member_id) : everyone) w.set(id, 1)
      break
    case 'subset':
      for (const p of split.parts) w.set(p.member_id, 1)
      break
    case 'shares':
      for (const p of split.parts) if ((p.shares ?? 0) > 0) w.set(p.member_id, p.shares ?? 0)
      break
    case 'exact':
      for (const p of split.parts) if ((p.amount ?? 0) > 0) w.set(p.member_id, p.amount ?? 0)
      break
    case 'personal':
      for (const p of payers.slice(0, 1)) w.set(p.member_id, 1)
      break
  }
  return w
}

/** Split `total` by weight, in join order. Only members with a weight appear. */
export function splitByWeight(
  total: number,
  weights: ReadonlyMap<Id, number>,
  members: readonly OrderedMember[],
): Map<Id, number> {
  const ids = inJoinOrder([...weights.keys()], members)
  const parts = allocate(
    total,
    ids.map((id) => weights.get(id) ?? 0),
  )
  return new Map(ids.map((id, i) => [id, parts[i] ?? 0]))
}

type SplitInput = Pick<Expense, 'split' | 'payers'>

/** Who owes what of `total` (settle currency, after conversion and refunds). */
export function owedShares(
  e: SplitInput,
  total: number,
  members: readonly OrderedMember[],
  everyone: readonly Id[],
): Map<Id, number> {
  return splitByWeight(total, splitWeights(e.split, e.payers, everyone), members)
}

/**
 * Who paid what of `total`, in proportion to what each payer put down. A
 * refund that came back lowers `total`, so it is credited to the payers
 * (product design §6.8: the money comes back to whoever paid).
 */
export function paidShares(e: SplitInput, total: number, members: readonly OrderedMember[]): Map<Id, number> {
  const w = new Map<Id, number>()
  for (const p of e.payers) w.set(p.member_id, (w.get(p.member_id) ?? 0) + p.amount)
  return splitByWeight(total, w, members)
}
