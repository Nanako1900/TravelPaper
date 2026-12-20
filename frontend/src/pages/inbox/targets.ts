import type { FilingTargetType } from '@/api/attachments.types'
import type { Book, Booking, DayDetail, Expense } from '@/api/types'
import { copy } from '@/copy'
import { formatMoney } from '@/lib/money'
import { formatDayLabel, formatItemTime, formatMonthDay } from '@/lib/time'

const t = copy.inbox.picker

/** One thing an inbox picture can be filed onto. */
export interface TargetOption {
  type: FilingTargetType
  id: string
  label: string
  detail: string
}

export function expenseOptions(expenses: Expense[], book: Book): TargetOption[] {
  return expenses.map((e) => ({
    type: 'expense',
    id: e.id,
    label: e.description ?? copy.ledger.categories[e.category] ?? t.noDescription,
    detail: `${formatMonthDay(e.date)} · ${formatMoney(e.amount, book)}`,
  }))
}

export function bookingOptions(bookings: Booking[]): TargetOption[] {
  return bookings.map((b) => ({
    type: 'booking',
    id: b.id,
    label: b.title,
    detail: t.bookingStatus[b.status] ?? '',
  }))
}

/** Every item of the loaded days, in day order. */
export function itemOptions(days: DayDetail[]): TargetOption[] {
  return days.flatMap((d) =>
    d.items.map((i) => {
      const time = formatItemTime(i.time).primary
      return {
        type: 'item' as const,
        id: i.id,
        label: i.title,
        detail: time ? `${formatDayLabel(d.day.date)} · ${time}` : formatDayLabel(d.day.date),
      }
    }),
  )
}

/** Case-insensitive match on the label and the detail line (dates, amounts, status). */
export function filterOptions(options: TargetOption[], query: string): TargetOption[] {
  const q = query.trim().toLowerCase()
  if (!q) return options
  return options.filter((o) => `${o.label} ${o.detail}`.toLowerCase().includes(q))
}
