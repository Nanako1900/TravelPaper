import type { Book, Member, TaxRefundOverview } from '@/api/types'
import { Money } from '@/components/ui'
import { copy } from '@/copy'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { nameOf } from '@/features/ledger/people'
import { formatDayLabel } from '@/lib/time'
import { departureCountdown, whoBrings } from './departure'

const t = taxRefundsCopy.departure

export interface DepartureBlockProps {
  book: Book
  members: Member[]
  data: TaxRefundOverview
  /** Today at the destination. */
  today: string
}

/** Pinned on the departure day and the day before: who brings what to customs, and how much it should bring back. */
export function DepartureBlock({ book, members, data, today }: DepartureBlockProps) {
  const when = departureCountdown(today, data.departure_date)
  const carry = whoBrings(data)
  if (when === null || carry.length === 0) return null
  const date = formatDayLabel(data.departure_date)
  return (
    <section aria-labelledby="tax-departure" className="px-page pt-4">
      <div className="flex flex-col gap-3 rounded-card bg-attention-soft p-card text-attention">
        <h2 id="tax-departure" className="m-0 text-section font-bold">
          {t.heading}
        </h2>
        <p className="m-0 text-secondary">{when === 0 ? t.today(date) : t.tomorrow(date)}</p>
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {carry.map((c) => (
            <li key={c.passport_member_id} className="flex flex-col gap-0.5 rounded-control bg-surface p-3 text-ink">
              <span className="text-body font-semibold">
                {t.bring(nameOf(c.passport_member_id, book.me, members), c.expenses.length)}
              </span>
              <span className="text-secondary text-ink-2">
                {c.expenses.map((e) => e.description ?? e.tax_refund?.store ?? '').join(copy.itinerary.nameSep)}
              </span>
              {c.expected > 0 && (
                <span className="text-secondary">
                  {t.expect}
                  <Money value={{ amount: c.expected, currency: c.currency }} book={book} className="font-semibold" />
                </span>
              )}
              {c.conditional > 0 && (
                <span className="text-secondary text-ink-2">
                  {t.ifQualifies}
                  <Money value={{ amount: c.conditional, currency: c.currency }} book={book} />
                </span>
              )}
            </li>
          ))}
        </ul>
        <p className="m-0 text-secondary">{t.reminder}</p>
      </div>
    </section>
  )
}
