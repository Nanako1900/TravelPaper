import { useRef } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { useBook, useMembers, withPastMembers } from '@/api/books'
import { useBalances, useBudget, useRates, useSettlement } from '@/api/ledger'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, ErrorState, PageHeader } from '@/components/ui'
import { copy } from '@/copy'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { useBookId } from '@/layouts/useBookId'
import { BudgetSection } from './BudgetSection'
import { ExpenseList } from './ExpenseList'
import { filtersFrom, type ListFilters } from './filters'
import { LedgerSkeleton } from './LedgerSkeleton'
import { MembersSection } from './MembersSection'
import { MySummary } from './MySummary'
import { RatesSection } from './RatesSection'
import { SettleSection } from './SettleSection'

const t = copy.ledger

/** /b/:bookId/ledger 账本 (product design §6). */
export function LedgerPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const past = useMembers(bookId)
  const queries = [overview, useBalances(bookId), useSettlement(bookId), useRates(bookId), useBudget(bookId)] as const

  if (queries.some((q) => q.isError)) {
    const failed = queries.filter((q) => q.isError)
    return (
      <div className="flex flex-col gap-4">
        <PageHeader title={t.title} />
        <div className="px-page">
          <ErrorState error={failed[0]?.error} onRetry={() => failed.forEach((q) => void q.refetch())} />
        </div>
      </div>
    )
  }
  if (!overview.isSuccess || queries.some((q) => q.isPending)) return <LedgerSkeleton />
  return <LedgerView book={overview.data.book} members={withPastMembers(overview.data.members, past.data?.items)} />
}

function LedgerView({ book, members }: { book: Book; members: Member[] }) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const filters = filtersFrom(params)
  const listRef = useRef<HTMLHeadingElement>(null)
  const sheet = useExpenseSheet(book, members)
  const balances = useBalances(book.id)
  const settlement = useSettlement(book.id)
  const rates = useRates(book.id)
  const budget = useBudget(book.id)
  const readOnly = book.archived
  const add = () => sheet.open({ kind: 'create' })

  const setFilters = (next: ListFilters, scroll = false) => {
    const q = new URLSearchParams()
    for (const [k, v] of Object.entries(next)) if (v) q.set(k, v)
    setParams(q, { replace: true })
    if (scroll) {
      listRef.current?.scrollIntoView?.({ block: 'start' })
      listRef.current?.focus()
    }
  }

  if (!balances.data || !settlement.data || !rates.data || !budget.data) return <LedgerSkeleton />

  return (
    <div className="flex flex-col gap-1 pb-4">
      <PageHeader
        title={t.title}
        eyebrow={book.title}
        action={
          !readOnly && (
            <Button variant="primary" pill onClick={add}>
              {t.add}
            </Button>
          )
        }
      />
      <MySummary book={book} summary={balances.data} />
      <MembersSection book={book} members={members} summary={balances.data} />
      <SettleSection book={book} members={members} settlement={settlement.data} />
      <RatesSection book={book} members={members} table={rates.data} />
      <BudgetSection book={book} members={members} budget={budget.data} onDrill={(f) => setFilters(f, true)} />
      <ExpenseList
        ref={listRef}
        book={book}
        members={members}
        filters={filters}
        onFilters={(f) => setFilters(f)}
        onOpen={(expense) => sheet.open({ kind: 'edit', expense })}
        onAdd={readOnly ? undefined : add}
        onAskAi={readOnly ? undefined : () => void navigate(routes.connectAi())}
      />
      {sheet.element}
    </div>
  )
}
