import type { Ref } from 'react'
import { useExpensePages, useExpenses } from '@/api/expenses'
import type { Book, Expense, Member } from '@/api/types'
import { Button, EmptyState, ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { formatMoney } from '@/lib/money'
import { ExportCsvLink } from './ExportCsvLink'
import { ExpenseFiltersBar } from './ExpenseFiltersBar'
import { ExpenseRow } from './ExpenseRow'
import { hasFilters, NO_FILTERS, toQuery, type ListFilters } from './filters'
import { listTotal } from './listMath'

const t = copy.ledger.list

interface Props {
  ref: Ref<HTMLHeadingElement>
  book: Book
  members: Member[]
  filters: ListFilters
  onFilters: (f: ListFilters) => void
  onOpen: (e: Expense) => void
  onAdd?: () => void
  onAskAi?: () => void
}

/** 明细: newest first, filterable; open one to edit or delete it. Personal ones are marked as only mine. */
export function ExpenseList({ ref, book, members, filters, onFilters, onOpen, onAdd, onAskAi }: Props) {
  const list = useExpensePages(book.id, toQuery(filters))
  const all = useExpenses(book.id)
  const filtered = hasFilters(filters)
  return (
    <section aria-labelledby="ledger-list" className="flex flex-col gap-3 px-page pt-6">
      <div className="flex items-center justify-between gap-3">
        <h2 id="ledger-list" ref={ref} tabIndex={-1} className="m-0 text-section font-bold">
          {t.heading}
        </h2>
        <ExportCsvLink book={book} />
      </div>
      <ExpenseFiltersBar
        book={book}
        members={members}
        filters={filters}
        all={all.data?.items ?? []}
        onChange={onFilters}
      />
      {filtered && (
        <Button variant="link" className="self-start" onClick={() => onFilters(NO_FILTERS)}>
          {t.clear}
        </Button>
      )}
      <ListBody {...{ list, book, members, filters, onOpen, onAdd, onAskAi, filtered }} />
    </section>
  )
}

interface BodyProps extends Omit<Props, 'ref' | 'onFilters'> {
  list: ReturnType<typeof useExpensePages>
  filtered: boolean
}

function ListBody({ list, book, members, filters, onOpen, onAdd, onAskAi, filtered }: BodyProps) {
  if (list.isPending)
    return (
      <LoadingRegion>
        <Skeleton className="h-32 w-full rounded-card" />
      </LoadingRegion>
    )
  if (list.isError) return <ErrorState error={list.error} onRetry={() => void list.refetch()} />
  const items = list.data.pages.flatMap((p) => p.items)
  const more = list.hasNextPage
  if (items.length === 0)
    return filtered ? (
      <p className="m-0 text-secondary text-ink-2">{t.emptyFiltered}</p>
    ) : (
      <EmptyState message={t.empty} onAskAi={onAskAi} onAdd={onAdd} />
    )
  const member = filters.member || null
  const total = { amount: listTotal(items, member, members), currency: book.settle_currency }
  return (
    <>
      <p className="m-0 text-secondary text-ink-2 tabular" aria-live="polite">
        {more ? (
          t.countShown(items.length)
        ) : (
          <>
            {t.count(items.length)} ·{' '}
            {member
              ? t.memberTotal(nameOf(member, book.me, members), formatMoney(total, book))
              : t.total(formatMoney(total, book))}
          </>
        )}
      </p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {items.map((e) => (
          <ExpenseRow key={e.id} expense={e} book={book} members={members} member={member} onOpen={() => onOpen(e)} />
        ))}
      </ul>
      {more && (
        <Button className="self-center" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
          {list.isFetchingNextPage ? t.loadingMore : t.more}
        </Button>
      )}
    </>
  )
}
