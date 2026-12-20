import { Link } from 'react-router'
import { useExpenses } from '@/api/expenses'
import type { BalanceSummary, Book } from '@/api/types'
import { routes } from '@/app/paths'
import { Card, Money, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { useSettled } from '@/features/ledger/useSettled'
import { PendingBalanceNote } from '@/features/outbox/PendingBalanceNote'
import { formatMoney } from '@/lib/money'

const t = copy.ledger.summary

/** One sentence about me (product design §6.4): who owes whom, refunds on the way, what cannot be converted. */
export function MySummary({ book, summary }: { book: Book; summary: BalanceSummary }) {
  const all = useExpenses(book.id)
  const expenses = all.data?.items ?? []
  const shared = expenses.filter((e) => e.split.mode !== 'personal')
  const unconverted = shared.filter((e) => e.effective === null).length
  const hasRefunds = expenses.some((e) => e.tax_refund)
  const net = summary.my_net
  const abs = { ...net, amount: Math.abs(net.amount) }
  const settled = useSettled(book.id, summary.settled)

  return (
    <section aria-labelledby="ledger-me" className="px-page pt-4">
      <h2 id="ledger-me" className="sr-only">
        {t.label}
      </h2>
      <Card className="flex flex-col gap-2">
        {settled ? (
          <div className="flex flex-col gap-1">
            <StatusTag tone="done" className="self-start">
              {t.settled}
            </StatusTag>
            <p className="m-0 text-body">{t.settledBody}</p>
          </div>
        ) : shared.length === 0 && all.isSuccess ? (
          <p className="m-0 text-body">{t.empty}</p>
        ) : (
          <MyNet
            net={net.amount}
            text={net.amount > 0 ? t.othersOweMe(formatMoney(abs, book)) : t.iOwe(formatMoney(abs, book))}
            book={book}
            summary={summary}
          />
        )}
        <PendingBalanceNote book={book} summary={summary} />
        {summary.pending_refunds.amount > 0 && (
          <p className="m-0 text-secondary text-ink-2">{t.pending(formatMoney(summary.pending_refunds, book))}</p>
        )}
        {unconverted > 0 && (
          <p className="m-0 text-secondary text-attention">
            {t.unconverted(unconverted)}{' '}
            <a href="#ledger-rates" className="font-medium">
              {t.fixRates}
            </a>
          </p>
        )}
        {summary.my_spent.amount > 0 && (
          <p className="m-0 text-secondary text-ink-3">{t.spent(formatMoney(summary.my_spent, book))}</p>
        )}
        {hasRefunds && (
          <Link
            to={routes.taxRefunds(book.id)}
            className="inline-flex min-h-target items-center text-[14px] font-medium"
          >
            {copy.ledger.toTaxRefunds}
          </Link>
        )}
      </Card>
    </section>
  )
}

function MyNet({ net, text, book, summary }: { net: number; text: string; book: Book; summary: BalanceSummary }) {
  if (net === 0) return <p className="m-0 text-body font-semibold">{t.even}</p>
  const receivable = net > 0
  return (
    <div className="flex flex-col gap-0.5">
      <p className="m-0 text-section font-bold">{text}</p>
      <p className={receivable ? 'm-0 text-secondary text-accent' : 'm-0 text-secondary text-payable'}>
        {receivable ? t.receivable : t.payable} <Money value={summary.my_net} book={book} signed />
      </p>
    </div>
  )
}
