import type { Money as MoneyValue, MoneyRange as MoneyRangeValue } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatMoney, formatMoneyRange, formatSignedMoney } from '@/lib/money'

interface MoneyProps {
  value: MoneyValue
  /** Show + / − always. Pair it with 应收/应付 text; never rely on the sign or color alone. */
  signed?: boolean
  className?: string
}

/** Currency symbol, thousands separators, tabular digits (ui.md §6 金额). */
export function Money({ value, signed = false, className }: MoneyProps) {
  return (
    <span className={cn('tabular whitespace-nowrap', className)}>
      {signed ? formatSignedMoney(value) : formatMoney(value)}
    </span>
  )
}

export function MoneyRange({ value, className }: { value: MoneyRangeValue; className?: string }) {
  return <span className={cn('tabular whitespace-nowrap', className)}>{formatMoneyRange(value)}</span>
}
