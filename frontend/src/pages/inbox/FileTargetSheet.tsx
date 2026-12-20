import { useQueries } from '@tanstack/react-query'
import { useId, useState } from 'react'
import type { FilingTargetType } from '@/api/attachments.types'
import { useBookings } from '@/api/bookings'
import { dayQuery } from '@/api/days'
import { useExpenses } from '@/api/expenses'
import type { Book, DaySummary } from '@/api/types'
import { BottomSheet, Button, Choice, ErrorState, Field, FieldGroup, inputClass, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { bookingOptions, expenseOptions, filterOptions, itemOptions, type TargetOption } from './targets'

const t = copy.inbox.picker
const KINDS: FilingTargetType[] = ['expense', 'booking', 'item']
const SHOWN = 30

interface Props {
  book: Book
  days: DaySummary[]
  busy: boolean
  onPick: (target: TargetOption) => void
  onClose: () => void
}

/** The options of one kind, loaded from this book: { options, pending, error, retry }. */
function useOptions(book: Book, days: DaySummary[], kind: FilingTargetType) {
  const expenses = useExpenses(book.id)
  const bookings = useBookings(book.id)
  const dayResults = useQueries({
    queries: days.map((d) => ({ ...dayQuery(book.id, d.date), enabled: kind === 'item' })),
  })
  if (kind === 'expense') {
    return {
      options: expenses.data ? expenseOptions(expenses.data.items, book) : [],
      pending: expenses.isPending,
      error: expenses.error,
      retry: () => void expenses.refetch(),
    }
  }
  if (kind === 'booking') {
    return {
      options: bookingOptions((bookings.data?.items ?? []).filter((b) => b.status !== 'dropped')),
      pending: bookings.isPending,
      error: bookings.error,
      retry: () => void bookings.refetch(),
    }
  }
  const failed = dayResults.find((r) => r.isError)
  return {
    options: itemOptions(dayResults.flatMap((r) => (r.data ? [r.data] : []))),
    pending: dayResults.some((r) => r.isPending),
    error: failed?.error ?? null,
    retry: () => dayResults.forEach((r) => r.isError && void r.refetch()),
  }
}

/** 归到…: pick an expense, a booking or an itinerary item of this book, with a search box. */
export function FileTargetSheet({ book, days, busy, onPick, onClose }: Props) {
  const [kind, setKind] = useState<FilingTargetType>('expense')
  const [query, setQuery] = useState('')
  const name = useId()
  const loaded = useOptions(book, days, kind)
  const found = filterOptions(loaded.options, query)
  return (
    <BottomSheet open onClose={onClose} title={t.title}>
      <div className="flex flex-col gap-4">
        <FieldGroup legend={t.kind}>
          <div className="flex flex-wrap gap-2">
            {KINDS.map((k) => (
              <Choice
                key={k}
                type="radio"
                name={name}
                value={k}
                checked={kind === k}
                label={t.kinds[k]}
                onChange={() => setKind(k)}
              />
            ))}
          </div>
        </FieldGroup>
        <Field label={t.search} hint={t.searchHint}>
          {(f) => (
            <input
              {...f}
              type="search"
              autoComplete="off"
              className={inputClass}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          )}
        </Field>
        {loaded.pending && (
          <div role="status" className="flex flex-col gap-2">
            <span className="sr-only">{t.loading}</span>
            <Skeleton className="h-12" />
            <Skeleton className="h-12" />
          </div>
        )}
        {!loaded.pending && loaded.error && <ErrorState error={loaded.error} onRetry={loaded.retry} />}
        {!loaded.pending && !loaded.error && (
          <Results options={found} empty={loaded.options.length === 0} busy={busy} onPick={onPick} />
        )}
      </div>
    </BottomSheet>
  )
}

function Results(props: { options: TargetOption[]; empty: boolean; busy: boolean; onPick: (o: TargetOption) => void }) {
  const { options, empty, busy, onPick } = props
  if (options.length === 0) return <p className="m-0 text-secondary text-ink-3">{empty ? t.noneYet : t.none}</p>
  return (
    <>
      <ul className="m-0 flex list-none flex-col divide-y divide-divider rounded-card border border-line p-0">
        {options.slice(0, SHOWN).map((o) => (
          <li key={o.id}>
            <Button
              variant="link"
              block
              disabled={busy}
              aria-label={t.pick(o.label)}
              className="h-auto flex-col items-start gap-0 px-3 py-2 text-left whitespace-normal text-ink"
              onClick={() => onPick(o)}
            >
              <span className="text-body font-medium">{o.label}</span>
              <span className="text-label font-normal text-ink-3">{o.detail}</span>
            </Button>
          </li>
        ))}
      </ul>
      {options.length > SHOWN && <p className="m-0 text-label text-ink-3">{t.more(options.length - SHOWN)}</p>}
    </>
  )
}
