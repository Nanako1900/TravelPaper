import type { Book, Expense, Member } from '@/api/types'
import { minorToDecimalString } from '@/lib/money'
import { bookExpenses, canSee, viewExpense } from './ledger'

/**
 * GET /books/{id}/expenses.csv as the mock serves it (api.md 账本). One row per
 * expense the viewer may see, oldest first; someone else's personal expenses
 * are left out like everywhere else. Column names are stable English keys (a
 * file format, not UI text); amounts are decimals in their currency; names
 * are the members' own names in this book. UTF-8 with a BOM so spreadsheet
 * apps read the Chinese correctly.
 */
export const CSV_COLUMNS = [
  'date',
  'description',
  'category',
  'amount',
  'currency',
  'paid_by',
  'split',
  'shared_with',
  'effective',
  'settle_currency',
  'tax_refund',
] as const

function cell(value: string): string {
  return /[",\r\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

function row(e: Expense, book: Book, nameOf: (id: string) => string): string[] {
  const v = viewExpense(e, book)
  const shared = e.split.parts.map((p) => nameOf(p.member_id))
  return [
    e.date,
    e.description ?? '',
    e.category,
    minorToDecimalString(e.amount.amount, e.amount.currency),
    e.amount.currency,
    e.payers.map((p) => nameOf(p.member_id)).join(' '),
    e.split.mode,
    shared.join(' '),
    v.effective ? minorToDecimalString(v.effective.amount, v.effective.currency) : '',
    book.settle_currency,
    e.tax_refund?.status ?? '',
  ]
}

export function expensesCsv(book: Book, members: Member[]): string {
  const nameOf = (id: string) => members.find((m) => m.id === id)?.name ?? ''
  const rows = bookExpenses(book.id)
    .filter((e) => canSee(e, book.me))
    .sort((a, b) => a.date.localeCompare(b.date) || a.created_at.localeCompare(b.created_at))
    .map((e) => row(e, book, nameOf).map(cell).join(','))
  return `\uFEFF${[CSV_COLUMNS.join(','), ...rows].join('\r\n')}\r\n`
}
