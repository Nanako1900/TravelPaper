import type { Money as MoneyValue, MoneyRange as MoneyRangeValue } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatMoney, formatMoneyRange, formatSignedMoney, type MoneyBook } from '@/lib/money'

interface MoneyProps {
  value: MoneyValue
  /** The book (or its two currencies): decides `¥` versus `JP¥` / `CN¥` (ui.md §6 金额). */
  book: MoneyBook
  /** Show + / − always. Pair it with 应收/应付 text; never rely on the sign or color alone. */
  signed?: boolean
  className?: string
}

/** Currency symbol, thousands separators, tabular digits (ui.md §6 金额). */
export function Money({ value, book, signed = false, className }: MoneyProps) {
  return (
    <span className={cn('tabular whitespace-nowrap', className)}>
      {signed ? formatSignedMoney(value, book) : formatMoney(value, book)}
    </span>
  )
}

interface MoneyRangeProps {
  value: MoneyRangeValue
  book: MoneyBook
  className?: string
}

export function MoneyRange({ value, book, className }: MoneyRangeProps) {
  return <span className={cn('tabular whitespace-nowrap', className)}>{formatMoneyRange(value, book)}</span>
}
