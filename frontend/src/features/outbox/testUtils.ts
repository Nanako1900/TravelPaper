import type { ExpenseFields } from '@/api/expenses'

/** A full 记一笔 body for the 示例之旅 (what `toFields` sends). */
export function sampleBody(amount = 1200, description: string | null = '车站便当'): ExpenseFields {
  return {
    date: '2026-12-30',
    description,
    category: 'food',
    amount: { amount, currency: 'JPY' },
    charged: null,
    payers: [{ member_id: 'm-a', amount }],
    split: { mode: 'equal', parts: [] },
    item_id: null,
    booking_id: null,
    tax_refund: null,
  }
}
