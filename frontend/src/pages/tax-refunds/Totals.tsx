import type { Book, TaxRefundOverview } from '@/api/types'
import { Money } from '@/components/ui'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'

const t = taxRefundsCopy.totals
const KEYS = ['pending_customs', 'customs_confirmed', 'refunded'] as const

/**
 * Three totals by status, in the local currency: waiting for customs, waiting for the money, arrived.
 * They count purchases below the threshold too, so they are not what is on its way (`refund_summary`).
 */
export function Totals({ book, totals }: { book: Book; totals: TaxRefundOverview['totals'] }) {
  return (
    <section aria-label={t.label} className="px-page pt-4">
      <dl className="m-0 grid grid-cols-3 gap-2">
        {KEYS.map((k) => (
          <div key={k} className="flex flex-col gap-1 rounded-card border border-line bg-surface p-3">
            <dt className="text-label text-ink-3">{t[k]}</dt>
            <dd className="m-0">
              <Money
                value={totals[k]}
                book={book}
                className={k === 'refunded' ? 'text-body font-bold text-done' : 'text-body font-bold'}
              />
            </dd>
          </div>
        ))}
      </dl>
      <p className="m-0 pt-2 text-label text-ink-3">{t.note}</p>
    </section>
  )
}
