import type { ExpenseFormValues } from '../expenseForm'

/** Fields that live under 更多: an error on any of them opens it. */
export const MORE_FIELDS = [
  'shares',
  'exact',
  'secondPayer',
  'secondAmount',
  'charged',
  'date',
  'trPassport',
  'trStore',
  'trDate',
  'trIncluded',
  'trEstimate',
  'trMethod',
] as const

/** Does this expense use anything under 更多? Then the sheet opens with it shown. */
export function usesMore(v: ExpenseFormValues): boolean {
  return (
    v.mode === 'shares' ||
    v.mode === 'exact' ||
    v.mode === 'personal' ||
    Boolean(v.secondPayer) ||
    Boolean(v.charged.trim()) ||
    v.taxRefund
  )
}
