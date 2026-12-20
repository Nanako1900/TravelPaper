import type { ExpenseFields } from '@/api/expenses'
import type { Currency, Id, Member, Rate } from '@/api/types'
import { convertedTotal, owedShares, paidShares, rateMap } from '@/features/ledger/engine'

/**
 * How my balance would move once the unsent expenses are in, computed with
 * the same money rules the server uses (features/ledger/engine): converted
 * with the agreed rates, split in join order. Only an estimate — shown as
 * one — because the server may still refuse one, or rates may change before
 * it arrives. null when any of them cannot be converted (no rate yet).
 */
export function pendingNetChange(
  pending: readonly Pick<ExpenseFields, 'amount' | 'charged' | 'payers' | 'split'>[],
  me: Id,
  members: readonly Pick<Member, 'id' | 'order' | 'status'>[],
  settle: Currency,
  rates: readonly Pick<Rate, 'currency' | 'rate'>[],
): number | null {
  const map = rateMap(rates)
  const everyone = members.filter((m) => m.status === 'active').map((m) => m.id)
  let change = 0
  for (const e of pending) {
    if (e.split.mode === 'personal') continue
    const total = convertedTotal(e, settle, map)
    if (!total) return null
    change += paidShares(e, total.amount, members).get(me) ?? 0
    change -= owedShares(e, total.amount, members, everyone).get(me) ?? 0
  }
  return change
}
