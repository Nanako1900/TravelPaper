import { useState } from 'react'
import type { Book, Budget, BudgetLine, Member } from '@/api/types'
import { Choice, FieldGroup, MoneyRange, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { formatMoney } from '@/lib/money'
import { formatDayLabel } from '@/lib/time'
import { NO_FILTERS, type ListFilters } from './filters'

const t = copy.ledger.budget

type View = 'day' | 'category' | 'member'
const VIEWS: View[] = ['day', 'category', 'member']

interface Row {
  key: string
  label: string
  line: BudgetLine
  filters: ListFilters
}

interface Props {
  book: Book
  members: Member[]
  budget: Budget
  /** Show the expenses behind a number. */
  onDrill: (filters: ListFilters) => void
}

function rowsOf(view: View, budget: Budget, book: Book, members: Member[]): Row[] {
  if (view === 'day')
    return budget.by_day.map((d) => ({
      key: d.date,
      label: d.date < book.start_date ? `${t.beforeTrip} ${formatDayLabel(d.date)}` : formatDayLabel(d.date),
      line: d,
      filters: { ...NO_FILTERS, date: d.date },
    }))
  if (view === 'category')
    return budget.by_category.map((c) => ({
      key: c.category,
      label: copy.ledger.categories[c.category] ?? c.category,
      line: c,
      filters: { ...NO_FILTERS, category: c.category },
    }))
  return budget.by_member.map((m) => ({
    key: m.member_id,
    label: nameOf(m.member_id, book.me, members),
    line: m,
    filters: { ...NO_FILTERS, member: m.member_id },
  }))
}

/**
 * 预算和实际 (product design §6.5): estimates stay ranges; every actual is a
 * button that filters 明细 to the expenses it is made of.
 */
export function BudgetSection({ book, members, budget, onDrill }: Props) {
  const [view, setView] = useState<View>('day')
  const rows = [
    { key: 'total', label: t.total, line: budget.total, filters: NO_FILTERS },
    ...rowsOf(view, budget, book, members),
  ]
  return (
    <section aria-labelledby="ledger-budget" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ledger-budget">{t.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.intro}</p>
      <FieldGroup legend={t.viewLabel}>
        <div className="flex flex-wrap gap-2">
          {VIEWS.map((v) => (
            <Choice
              key={v}
              type="radio"
              name="budget-view"
              value={v}
              checked={view === v}
              onChange={() => setView(v)}
              label={t.views[v]}
            />
          ))}
        </div>
      </FieldGroup>
      <table className="w-full border-separate border-spacing-0 rounded-card border border-line bg-surface text-left">
        <thead>
          <tr className="text-label text-ink-3">
            <th scope="col" className="px-4 py-2 font-medium">
              <span className="sr-only">{t.views[view]}</span>
            </th>
            <th scope="col" className="px-2 py-2 text-right font-medium">
              {t.estimate}
            </th>
            <th scope="col" className="px-4 py-2 text-right font-medium">
              {t.actual}
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className={r.key === 'total' ? 'font-semibold' : undefined}>
              <th scope="row" className="border-t border-divider px-4 py-1 text-left text-[14px] font-medium">
                {r.label}
              </th>
              <td className="border-t border-divider px-2 py-1 text-right text-secondary text-ink-2">
                {r.line.estimate ? <MoneyRange value={r.line.estimate} book={book} /> : t.noEstimate}
              </td>
              <td className="border-t border-divider px-2 py-1 text-right">
                <button
                  type="button"
                  aria-label={t.seeItems(r.label, formatMoney(r.line.actual, book))}
                  onClick={() => onDrill(r.filters)}
                  className="min-h-target rounded-control px-2 text-[14px] font-semibold text-accent tabular underline-offset-2 hover:underline"
                >
                  {formatMoney(r.line.actual, book)}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
