import type { Expense, Id, TaxRefundOverview } from '@/api/types'
import { daysBetween } from '@/lib/time'

/** "出境前先办退税" shows on the departure day and this many days before it (product design §6.8). */
export const DEPARTURE_WINDOW_DAYS = 1

export interface Carry {
  passport_member_id: Id
  expenses: Expense[]
  /** Sum of the estimates that will come back, in the tax currency. */
  expected: number
  /**
   * Estimates of purchases still below the shop-day threshold: they only come
   * back if the shop's total reaches it, so they are not counted as certain.
   */
  conditional: number
  currency: string
}

const belowThreshold = (e: Expense): boolean => e.tax_refund?.hints.some((h) => h.kind === 'below_threshold') ?? false

/** 0 on the departure day, 1 the day before; null at any other time. */
export function departureCountdown(today: string, departure: string): 0 | 1 | null {
  const n = daysBetween(today, departure)
  return n >= 0 && n <= DEPARTURE_WINDOW_DAYS ? (n as 0 | 1) : null
}

/** Who brings which purchases to customs: those still waiting for it, per passport. */
export function whoBrings(data: TaxRefundOverview): Carry[] {
  return data.groups
    .map((g) => {
      const expenses = g.expenses.filter((e) => e.tax_refund?.status === 'pending_customs')
      const currency = expenses[0]?.tax_refund?.estimated_refund.currency ?? g.estimated.currency
      const sum = (list: Expense[]) =>
        list.reduce(
          (n, e) =>
            n + (e.tax_refund?.estimated_refund.currency === currency ? e.tax_refund.estimated_refund.amount : 0),
          0,
        )
      const expected = sum(expenses.filter((e) => !belowThreshold(e)))
      const conditional = sum(expenses.filter(belowThreshold))
      return { passport_member_id: g.passport_member_id, expenses, expected, conditional, currency }
    })
    .filter((c) => c.expenses.length > 0)
}
