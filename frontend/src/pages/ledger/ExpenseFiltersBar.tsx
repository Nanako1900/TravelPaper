import type { Book, Expense, Member } from '@/api/types'
import { Field, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { CATEGORIES } from '@/features/ledger/expenseForm'
import { dateRange, formatDayLabel } from '@/lib/time'
import type { ListFilters } from './filters'

const t = copy.ledger.list
const REFUNDS = ['pending_customs', 'customs_confirmed', 'refunded', 'failed']

interface Props {
  book: Book
  members: Member[]
  filters: ListFilters
  /** Every visible expense, to offer the dates that have some. */
  all: Expense[]
  onChange: (f: ListFilters) => void
}

/** By day, category, person and tax-refund state (the same conditions api.md offers). */
export function ExpenseFiltersBar({ book, members, filters, all, onChange }: Props) {
  const dates = [...new Set([...dateRange(book.start_date, book.end_date), ...all.map((e) => e.date), filters.date])]
    .filter(Boolean)
    .sort()
  const set = (key: keyof ListFilters) => (e: React.ChangeEvent<HTMLSelectElement>) =>
    onChange({ ...filters, [key]: e.target.value })
  return (
    <div className="grid grid-cols-2 gap-2">
      <Field label={t.day}>
        {(f) => (
          <select {...f} className={inputClass} value={filters.date} onChange={set('date')}>
            <option value="">{t.allDays}</option>
            {dates.map((d) => (
              <option key={d} value={d}>
                {formatDayLabel(d)}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t.category}>
        {(f) => (
          <select {...f} className={inputClass} value={filters.category} onChange={set('category')}>
            <option value="">{t.allCategories}</option>
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {copy.ledger.categories[c]}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t.person}>
        {(f) => (
          <select {...f} className={inputClass} value={filters.member} onChange={set('member')}>
            <option value="">{t.allPeople}</option>
            {members.map((m) => (
              <option key={m.id} value={m.id}>
                {m.id === book.me ? copy.ledger.sheet.payerYou(m.name) : m.name}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t.refund}>
        {(f) => (
          <select {...f} className={inputClass} value={filters.refund} onChange={set('refund')}>
            <option value="">{t.anyRefund}</option>
            <option value="any">{t.refundAny}</option>
            {REFUNDS.map((s) => (
              <option key={s} value={s}>
                {taxRefundsCopy.status[s]}
              </option>
            ))}
          </select>
        )}
      </Field>
    </div>
  )
}
