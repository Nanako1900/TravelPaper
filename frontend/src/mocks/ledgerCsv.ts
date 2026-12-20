import type { Book, Expense, Member } from '@/api/types'
import { minorToDecimalString } from '@/lib/money'
import { bookExpenses, canSee, viewExpense } from './ledger'

/**
 * GET /books/{id}/expenses.csv in the format the PM asked for (2026-12-20):
 * the backend's 12 columns, then who paid and who shares it; amounts as
 * decimals in their currency; UTF-8 with a BOM so spreadsheet apps read the
 * Chinese correctly. The backend still serves 12 columns, no BOM and amounts
 * in minor units — the page only links to the file, so it works with both.
 * Shared expenses plus the viewer's own personal ones, oldest first. A
 * description that a spreadsheet would read as a formula gets a `'` prefix,
 * like the backend's.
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
  'paid_by',
  'shared_with',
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

function row(e: Expense, book: Book, members: Member[], nameOf: (id: string) => string): string[] {
  const v = viewExpense(e, book)
  const everyone = members.filter((m) => m.status === 'active').map((m) => m.id)
  const sharers =
    e.split.mode === 'equal' && e.split.parts.length === 0 ? everyone : e.split.parts.map((p) => p.member_id)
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
    e.payers.map((p) => text(nameOf(p.member_id))).join(' '),
    sharers.map((id) => text(nameOf(id))).join(' '),
  ]
}

export function expensesCsv(book: Book, members: Member[]): string {
  const nameOf = (id: string) => members.find((m) => m.id === id)?.name ?? ''
  const rows = bookExpenses(book.id)
    .filter((e) => canSee(e, book.me))
    .sort((a, b) => a.date.localeCompare(b.date) || a.created_at.localeCompare(b.created_at))
    .map((e) => row(e, book, members, nameOf).map(quoted).join(','))
  return `\uFEFF${[CSV_COLUMNS.join(','), ...rows].join('\r\n')}\r\n`
}
