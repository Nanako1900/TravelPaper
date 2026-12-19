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
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {rows.map((r) => (
          <li
            key={r.key}
            className="flex items-center justify-between gap-3 border-b border-divider py-1.5 pl-4 pr-2 last:border-b-0"
          >
            <div className="flex min-w-0 flex-col">
              <span className={r.key === 'total' ? 'text-body font-bold' : 'text-[14px] font-medium'}>{r.label}</span>
              <span className="text-label text-ink-3">
                {t.estimate} {r.line.estimate ? <MoneyRange value={r.line.estimate} book={book} /> : t.noEstimate}
              </span>
            </div>
            <button
              type="button"
              aria-label={t.seeItems(r.label, formatMoney(r.line.actual, book))}
              onClick={() => onDrill(r.filters)}
              className="flex min-h-target flex-none flex-col items-end justify-center rounded-control px-2 text-accent underline-offset-2 hover:underline"
            >
              <span className="text-label text-ink-3">{t.actual}</span>
              <span className="text-[14px] font-semibold tabular">{formatMoney(r.line.actual, book)}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}
