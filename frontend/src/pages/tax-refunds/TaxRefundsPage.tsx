import { useBook, useNamedMembers } from '@/api/books'
import { useTaxRefunds } from '@/api/ledger'
import type { Book, Member, TaxRefundOverview } from '@/api/types'
import { routes } from '@/app/paths'
import { EmptyState, ErrorState, LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { DepartureBlock } from '@/features/ledger/taxRefund/DepartureBlock'
import { useBookId } from '@/layouts/useBookId'
import { todayIn } from '@/lib/time'
import { PassportGroup } from './PassportGroup'
import { RulesSection } from './RulesSection'
import { Totals } from './Totals'
import { useRefundActions } from './useRefundActions'

const t = taxRefundsCopy

/** /b/:bookId/ledger/tax-refunds 退税 (product design §6.8). */
export function TaxRefundsPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const refunds = useTaxRefunds(bookId)
  const failed = overview.isError ? overview : refunds.isError ? refunds : null
  if (failed)
    return (
      <div className="flex flex-col gap-4">
        <PageHeader title={t.title} backTo={routes.ledger(bookId)} />
        <div className="px-page">
          <ErrorState error={failed.error} onRetry={() => failed.refetch()} />
        </div>
      </div>
    )
  if (!overview.isSuccess || !refunds.isSuccess)
    return (
      <div className="flex flex-col gap-1">
        <PageHeader
          title={t.title}
          eyebrow={overview.data?.book.title ?? <Skeleton className="my-0.5 h-3.5 w-20" />}
          backTo={routes.ledger(bookId)}
        />
        <p className="m-0 px-page pt-1 text-secondary text-ink-3">{t.intro}</p>
        <LoadingRegion>
          <div className="flex flex-col gap-4 px-page pt-4">
            <Skeleton className="h-[62px] w-full rounded-card" />
            <Skeleton className="h-6 w-20" />
            <Skeleton className="h-[420px] w-full rounded-card" />
          </div>
        </LoadingRegion>
      </div>
    )
  return <TaxRefundsView book={overview.data.book} members={members} data={refunds.data} />
}

function TaxRefundsView({ book, members, data }: { book: Book; members: Member[]; data: TaxRefundOverview }) {
  const actions = useRefundActions(book.id)
  const sheet = useExpenseSheet(book, members)
  const today = todayIn(book.timezone)
  const empty = data.groups.length === 0
  return (
    <div className="flex flex-col gap-1 pb-4">
      <PageHeader title={t.title} eyebrow={book.title} backTo={routes.ledger(book.id)} />
      <p className="m-0 px-page pt-1 text-secondary text-ink-3">{t.intro}</p>
      <DepartureBlock book={book} members={members} data={data} today={today} />
      {empty ? (
        <div className="px-page pt-4">
          <EmptyState
            message={t.empty}
            onAdd={book.archived ? undefined : () => sheet.open({ kind: 'create', prefill: { taxRefund: true } })}
          />
        </div>
      ) : (
        <>
          <Totals book={book} totals={data.totals} />
          {data.groups.map((g) => (
            <PassportGroup key={g.passport_member_id} book={book} members={members} group={g} actions={actions} />
          ))}
        </>
      )}
      <RulesSection book={book} />
      {actions.receiveSheet}
      {sheet.element}
    </div>
  )
}
