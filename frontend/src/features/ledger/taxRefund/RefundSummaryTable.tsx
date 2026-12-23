import type { Book, RefundSummary } from '@/api/types'
import { Money } from '@/components/ui'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { anyRefunds } from './anyRefunds'

const t = taxRefundsCopy.summary
const SCOPES = ['mine', 'shared'] as const

/**
 * Refunds not here yet, as the server adds them up (`refund_summary`): on
 * their way and below the threshold, mine and shared, each on its own. The
 * two rows overlap, so there is no total. Nothing when there are none.
 */
export function RefundSummaryTable({ book, refunds }: { book: Book; refunds: RefundSummary }) {
  if (!anyRefunds(refunds)) return null
  const counts = (field: 'missing_rate_count' | 'unknown_threshold_count') =>
    SCOPES.filter((k) => refunds[k][field] > 0).map((k) => t.count(t[k], refunds[k][field]))
  const missing = counts('missing_rate_count')
  const unknown = counts('unknown_threshold_count')
  return (
    <div className="flex flex-col gap-1">
      <table className="w-full border-collapse text-secondary">
        <caption className="pb-1 text-left font-semibold text-ink-2">{t.label}</caption>
        <thead>
          <tr className="text-label text-ink-3">
            <th scope="col" className="p-0 text-left font-normal">
              <span className="sr-only">{t.scope}</span>
            </th>
            <th scope="col" className="p-0 text-right font-normal">
              {t.inTransit}
            </th>
            <th scope="col" className="p-0 text-right font-normal">
              {t.below}
            </th>
          </tr>
        </thead>
        <tbody>
          {SCOPES.map((k) => (
            <tr key={k}>
              <th scope="row" className="p-0 py-0.5 text-left font-normal text-ink-2">
                {t[k]}
              </th>
              <td className="p-0 py-0.5 text-right">
                <Money value={refunds[k].in_transit} book={book} className="font-semibold" />
              </td>
              <td className="p-0 py-0.5 text-right text-ink-2">
                <Money value={refunds[k].below_threshold} book={book} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="m-0 text-label text-ink-3">{t.overlap}</p>
      {missing.length > 0 && <p className="m-0 text-secondary text-attention">{t.missingRate(missing)}</p>}
      {unknown.length > 0 && <p className="m-0 text-secondary text-attention">{t.unknownThreshold(unknown)}</p>}
    </div>
  )
}
