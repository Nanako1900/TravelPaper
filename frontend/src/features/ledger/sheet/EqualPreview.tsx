import { useWatch, type UseFormReturn } from 'react-hook-form'
import { copy } from '@/copy'
import { formatMoney, parseMoney, type MoneyBook } from '@/lib/money'
import { allocate } from '../engine'
import type { ExpenseFormValues } from '../expenseForm'

const t = copy.ledger.sheet

/** "3 个人，每人 JP¥1,000" under the amount, once there is a valid amount and someone to split it. */
export function EqualPreview({
  form,
  n,
  book,
}: {
  form: UseFormReturn<ExpenseFormValues>
  n: number
  book: MoneyBook
}) {
  const [amount, currency] = useWatch({ control: form.control, name: ['amount', 'currency'] })
  const total = amount.trim() ? parseMoney(amount, currency) : null
  if (!total || n === 0) return null
  const parts = allocate(
    total,
    Array.from({ length: n }, () => 1),
  )
  const low = Math.min(...parts)
  const high = Math.max(...parts)
  const fmt = (a: number) => formatMoney({ amount: a, currency }, book)
  return (
    <p className="m-0 text-secondary text-ink-2 tabular">
      {low === high ? t.equalPreview(n, fmt(low)) : t.equalPreviewUneven(n, fmt(low), fmt(high))}
    </p>
  )
}
