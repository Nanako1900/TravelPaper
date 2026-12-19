import type { ExpenseFilters } from '@/api/expenses'
import type { TaxRefundStatus } from '@/api/types'

/** The 明细 filters, kept in the URL (`?date=&category=&member=&refund=`) so a budget number can link to them. */
export interface ListFilters {
  date: string
  category: string
  member: string
  refund: string
}

const REFUNDS = ['any', 'pending_customs', 'customs_confirmed', 'refunded', 'failed']

export function filtersFrom(params: URLSearchParams): ListFilters {
  const refund = params.get('refund') ?? ''
  return {
    date: params.get('date') ?? '',
    category: params.get('category') ?? '',
    member: params.get('member') ?? '',
    refund: REFUNDS.includes(refund) ? refund : '',
  }
}

export const NO_FILTERS: ListFilters = { date: '', category: '', member: '', refund: '' }

export const hasFilters = (f: ListFilters): boolean => Boolean(f.date || f.category || f.member || f.refund)

/** The same conditions, as the expense list's query (api.md: "用同样的条件去查账的列表"). */
export function toQuery(f: ListFilters): ExpenseFilters {
  return {
    date: f.date || undefined,
    category: f.category || undefined,
    member_id: f.member || undefined,
    tax_refund: (f.refund || undefined) as 'any' | TaxRefundStatus | undefined,
  }
}
