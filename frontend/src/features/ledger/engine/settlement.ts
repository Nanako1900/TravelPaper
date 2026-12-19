import type { Id } from '@/api/types'

export interface Net {
  member_id: Id
  /** Positive = should receive. */
  net: number
  order: number
}

export interface SuggestedTransfer {
  from_member_id: Id
  to_member_id: Id
  amount: number
}

const byNeed = (a: Net, b: Net) => Math.abs(b.net) - Math.abs(a.net) || a.order - b.order

/**
 * Few transfers that bring every net to zero: the one who owes most pays the
 * one owed most, as much as they can, and so on. Ties go by join order, so
 * the same nets always give the same list (architecture.md §4.7). At most
 * n − 1 transfers for n people.
 */
export function suggestTransfers(nets: readonly Net[]): SuggestedTransfer[] {
  const owed = nets.filter((n) => n.net > 0).map((n) => ({ ...n }))
  const owing = nets.filter((n) => n.net < 0).map((n) => ({ ...n }))
  const out: SuggestedTransfer[] = []
  for (;;) {
    owed.sort(byNeed)
    owing.sort(byNeed)
    const to = owed[0]
    const from = owing[0]
    if (!to || !from || to.net <= 0 || from.net >= 0) break
    const amount = Math.min(to.net, -from.net)
    out.push({ from_member_id: from.member_id, to_member_id: to.member_id, amount })
    to.net -= amount
    from.net += amount
    if (to.net === 0) owed.shift()
    if (from.net === 0) owing.shift()
  }
  return out
}
