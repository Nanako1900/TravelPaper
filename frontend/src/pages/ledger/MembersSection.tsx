import type { BalanceSummary, Book, Member } from '@/api/types'
import { MemberAvatar, Money, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { formatMoney } from '@/lib/money'

const t = copy.ledger.members

/** 每个人: paid, owed, net; and who should pay next (product design §6.4). */
export function MembersSection({ book, members, summary }: { book: Book; members: Member[]; summary: BalanceSummary }) {
  const next = summary.suggested_payer_member_id
  const rows = summary.balances
    .map((b) => ({ b, m: members.find((x) => x.id === b.member_id) }))
    .filter((r): r is { b: (typeof summary.balances)[number]; m: Member } => Boolean(r.m))
    .sort((a, b) => a.m.order - b.m.order)
  return (
    <section aria-labelledby="ledger-members" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ledger-members">{t.heading}</SectionHeading>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {rows.map(({ b, m }) => (
          <li key={m.id} className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
            <MemberAvatar member={m} />
            <div className="flex min-w-0 flex-1 flex-col">
              <span className="text-body font-semibold">
                {m.id === book.me ? copy.ledger.sheet.payerYou(m.name) : m.name}
              </span>
              <span className="text-secondary text-ink-3 tabular">
                {t.paidOwed(formatMoney(b.paid, book), formatMoney(b.owed, book))}
              </span>
            </div>
            <NetTag net={b.net} book={book} />
          </li>
        ))}
      </ul>
      {next && (
        <p className="m-0 text-secondary text-ink-2">
          {next === book.me ? t.nextMe : t.next(nameOf(next, book.me, members))}
        </p>
      )}
    </section>
  )
}

function NetTag({ net, book }: { net: BalanceSummary['my_net']; book: Book }) {
  if (net.amount === 0) return <span className="text-secondary text-ink-3">{t.even}</span>
  const receivable = net.amount > 0
  return (
    <span className={receivable ? 'flex flex-col items-end text-accent' : 'flex flex-col items-end text-payable'}>
      <span className="text-label font-semibold">{receivable ? t.receivable : t.payable}</span>
      <Money value={net} book={book} signed className="text-[14px] font-semibold" />
    </span>
  )
}
