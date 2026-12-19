import type { Expense, Id, TaxRefundOverview } from '@/api/types'
import { daysBetween } from '@/lib/time'
import { DEPARTURE_WINDOW_DAYS } from './rules'

export interface Carry {
  passport_member_id: Id
  expenses: Expense[]
  /** Sum of the estimates, in the tax currency. */
  expected: number
  currency: string
}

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
      const expected = expenses.reduce(
        (n, e) => n + (e.tax_refund?.estimated_refund.currency === currency ? e.tax_refund.estimated_refund.amount : 0),
        0,
      )
      return { passport_member_id: g.passport_member_id, expenses, expected, currency }
    })
    .filter((c) => c.expenses.length > 0)
}
