import type { TaxRefundHint } from '@/api/types'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { formatMoney, type MoneyBook } from '@/lib/money'
import { formatMonthDay } from '@/lib/time'

const t = taxRefundsCopy.hints

/** `tax_refund.hints` are codes with data (data-model.md); the words live in copy/taxRefunds. */
export function hintText(h: TaxRefundHint, book: MoneyBook): string {
  switch (h.kind) {
    case 'below_threshold':
      return t.below_threshold(
        formatMoney(h.store_day_total, book),
        formatMoney(h.shortfall, book),
        formatMoney({ amount: h.store_day_total.amount + h.shortfall.amount, currency: h.shortfall.currency }, book),
      )
    case 'leave_by':
      return t.leave_by(formatMonthDay(h.date))
    case 'consumable':
      return t.consumable
  }
}
