import type { Expense, Id, Member } from '@/api/types'
import { owedShares } from '@/features/ledger/engine'
import { activeInOrder } from '@/features/ledger/people'

/** What `member` owes of this expense, in the settle currency; null when it cannot be converted or is personal. */
export function shareOf(e: Expense, member: Id, members: Member[]): number | null {
  if (!e.effective || e.split.mode === 'personal') return null
  const everyone = activeInOrder(members).map((m) => m.id)
  return owedShares(e, e.effective.amount, members, everyone).get(member) ?? 0
}

/**
 * The total under the list, so it matches the budget number it came from:
 * the shared expenses' effective amounts, or one person's shares of them.
 */
export function listTotal(expenses: Expense[], member: Id | null, members: Member[]): number {
  return expenses.reduce((n, e) => {
    if (e.split.mode === 'personal' || !e.effective) return n
    return n + (member ? (shareOf(e, member, members) ?? 0) : e.effective.amount)
  }, 0)
}
