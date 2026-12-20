import { Link } from 'react-router'
import { useBalances, useSettlement } from '@/api/ledger'
import type { BalanceSummary, Book, Member, Settlement } from '@/api/types'
import { routes } from '@/app/paths'
import { ButtonLink, Card, ErrorState, LoadingRegion, SectionHeading, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { useSettled } from '@/features/ledger/useSettled'
import { formatMoney } from '@/lib/money'
import { formatDayLabel } from '@/lib/time'

const t = copy.today.after
const s = copy.ledger.summary

/** 回来后: what is left to settle, refunds still on the way, and the way to the trip book (product design §2). */
export function AfterTrip({ book, members, today }: { book: Book; members: Member[]; today: string }) {
  const balances = useBalances(book.id)
  const settlement = useSettlement(book.id)
  const failed = balances.isError ? balances : settlement.isError ? settlement : null
  return (
    <>
      <section aria-labelledby="after-h" className="flex flex-col gap-1.5 px-page pb-1 pt-6">
        <div className="text-label text-ink-3">{t.phaseLine(formatDayLabel(today))}</div>
        <h1 id="after-h" className="m-0 text-display font-bold tracking-[-0.01em]">
          {t.heading}
        </h1>
      </section>
      {failed && (
        <div className="px-page pt-5">
          <ErrorState error={failed.error} onRetry={() => void failed.refetch()} />
        </div>
      )}
      {!failed && (!balances.data || !settlement.data) && (
        <LoadingRegion>
          <div className="flex flex-col gap-3 px-page pt-5">
            <Skeleton className="h-[110px]" />
            <Skeleton className="h-[80px]" />
          </div>
        </LoadingRegion>
      )}
      {balances.data && settlement.data && (
        <LeftToSettle book={book} members={members} summary={balances.data} settlement={settlement.data} />
      )}
      <section aria-labelledby="after-book-h" className="flex flex-col gap-3 px-page pt-6">
        <SectionHeading id="after-book-h">{t.bookHeading}</SectionHeading>
        <Card className="flex flex-col gap-3">
          <p className="m-0 text-[14px] text-ink-2">{t.bookBody}</p>
          <ButtonLink to={routes.book(book.id)} variant="primary" className="self-start">
            {t.toBook}
          </ButtonLink>
        </Card>
      </section>
    </>
  )
}

interface SettleProps {
  book: Book
  members: Member[]
  summary: BalanceSummary
  settlement: Settlement
}

function LeftToSettle({ book, members, summary, settlement }: SettleProps) {
  const waiting = settlement.transfers.filter((x) => x.status === 'sent' && x.to_member_id === book.me)
  const mine = summary.balances.find((b) => b.member_id === book.me)
  const refunds = mine?.pending_refunds.amount ? mine.pending_refunds : null
  const net = summary.my_net.amount
  const money = (m: Parameters<typeof formatMoney>[0]) => formatMoney(m, book)
  const settled = useSettled(book.id, summary.settled)
  const clear = settled && waiting.length === 0 && summary.pending_refunds.amount === 0
  if (clear) return <p className="m-0 px-page pt-4 text-body text-done">{t.allClear}</p>
  return (
    <>
      <section aria-labelledby="after-settle-h" className="flex flex-col gap-3 px-page pt-5">
        <SectionHeading id="after-settle-h">{t.settleHeading}</SectionHeading>
        <Card className="flex flex-col gap-2">
          <p className="m-0 text-[16px] font-semibold">
            {settled
              ? s.settled
              : net > 0
                ? s.othersOweMe(money(summary.my_net))
                : net < 0
                  ? s.iOwe(money({ ...summary.my_net, amount: -net }))
                  : s.even}
          </p>
          {waiting.map((x) => (
            <p key={x.id ?? `${x.from_member_id}`} className="m-0 text-secondary text-attention">
              {t.toConfirm(nameOf(x.from_member_id, book.me, members), money(x.amount))}
            </p>
          ))}
          <p className="m-0 text-secondary text-ink-3">{s.spent(money(summary.my_spent))}</p>
          <Link to={routes.ledger(book.id)} className="flex min-h-target items-center text-[14px] font-semibold">
            {waiting.length > 0 ? t.confirmInLedger : t.toLedger}
          </Link>
        </Card>
      </section>
      {summary.pending_refunds.amount > 0 && (
        <section aria-labelledby="after-refunds-h" className="flex flex-col gap-3 px-page pt-6">
          <SectionHeading id="after-refunds-h">{t.refundsHeading}</SectionHeading>
          <Card className="flex flex-col gap-1">
            <p className="m-0 text-body">
              {refunds ? t.refundsMine(money(refunds)) : t.refundsBook(money(summary.pending_refunds))}
            </p>
            <Link to={routes.taxRefunds(book.id)} className="flex min-h-target items-center text-[14px] font-semibold">
              {t.toRefunds}
            </Link>
          </Card>
        </section>
      )}
    </>
  )
}
