import type { Leg } from '@/api/types'
import { copy } from '@/copy'
import type { MoneyBook } from '@/lib/money'
import { Money } from './Money'

/** Dashed connector between two items: mode, duration, cost, and "看这一段" (ui.md §6 路段). */
export function LegConnector({
  leg,
  book,
}: {
  leg: Pick<Leg, 'mode' | 'minutes' | 'cost' | 'note' | 'maps_url'>
  book: MoneyBook
}) {
  return (
    <div className="flex items-center gap-3 py-1 pl-[25px]">
      <span aria-hidden="true" className="h-10 w-0 flex-none border-l-2 border-dashed border-line-strong" />
      <div className="flex min-w-0 flex-1 flex-col text-secondary text-ink-2">
        <span>
          {copy.ui.leg.modes[leg.mode]}
          {leg.minutes !== null && ` · ${copy.ui.leg.minutes(leg.minutes)}`}
          {leg.cost && (
            <>
              {' · '}
              <Money value={leg.cost} book={book} />
            </>
          )}
        </span>
        {leg.note && <span className="text-label text-ink-3">{leg.note}</span>}
      </div>
      {leg.maps_url && (
        <a
          href={leg.maps_url}
          target="_blank"
          rel="noopener noreferrer"
          className="flex min-h-target flex-none items-center text-secondary font-semibold"
        >
          {copy.ui.leg.view}
        </a>
      )}
    </div>
  )
}
