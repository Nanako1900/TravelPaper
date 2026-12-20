import type { Book, Expense, Member } from '@/api/types'
import { minorToDecimalString } from '@/lib/money'
import { bookExpenses, canSee, viewExpense } from './ledger'

/**
 * GET /books/{id}/expenses.csv as openapi 0.7.0 has it (backend ledger/csv.go):
 * UTF-8 with a BOM, amounts as decimals in their currency, and last the
 * `payers` and `participants` columns: names in the order the expense keeps
 * them, joined with 、. Shared expenses plus the viewer's own personal ones,
 * oldest first. A description or a name column that a spreadsheet would read
 * as a formula gets a `'` prefix, like the backend's.
 */
export const CSV_COLUMNS = [
  'id',
  'date',
  'description',
  'category',
  'amount',
  'currency',
  'charged_amount',
  'charged_currency',
  'effective_amount',
  'settle_currency',
  'split_mode',
  'tax_refund_status',
  'payers',
  'participants',
] as const

function quoted(value: string): string {
  return /[",\r\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

/** Text a person wrote stays text when opened in a spreadsheet. */
function text(value: string): string {
  const first = value.trimStart()[0]
  return first && '=+-@＝＋－＠'.includes(first) ? `'${value}` : value
}

const decimal = (m: { amount: number; currency: string } | null | undefined) =>
  m ? minorToDecimalString(m.amount, m.currency) : ''

function row(e: Expense, book: Book, nameOf: (id: string) => string): string[] {
  const v = viewExpense(e, book)
  const names = (ids: string[]) => text(ids.map(nameOf).join('、'))
  return [
    e.id,
    e.date,
    text(e.description ?? ''),
    e.category,
    decimal(e.amount),
    e.amount.currency,
    decimal(e.charged),
    e.charged?.currency ?? '',
    decimal(v.effective),
    book.settle_currency,
    e.split.mode,
    e.tax_refund?.status ?? '',
    names(e.payers.map((p) => p.member_id)),
    names(e.split.parts.map((p) => p.member_id)),
  ]
}

export function expensesCsv(book: Book, members: Member[]): string {
  const nameOf = (id: string) => members.find((m) => m.id === id)?.name ?? ''
  const rows = bookExpenses(book.id)
    .filter((e) => canSee(e, book.me))
    .sort((a, b) => a.date.localeCompare(b.date) || a.created_at.localeCompare(b.created_at))
    .map((e) => row(e, book, nameOf).map(quoted).join(','))
  return `\uFEFF${[CSV_COLUMNS.join(','), ...rows].join('\r\n')}\r\n`
}
