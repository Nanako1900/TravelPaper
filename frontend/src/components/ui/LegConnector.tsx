import type { ReactNode } from 'react'
import type { Leg } from '@/api/types'
import { copy } from '@/copy'
import type { MoneyBook } from '@/lib/money'
import { Money } from './Money'
import { NoteText } from './NoteText'

interface LegConnectorProps {
  leg: Pick<Leg, 'mode' | 'line' | 'minutes' | 'cost' | 'cost_per_person' | 'note' | 'maps_url'>
  /** The book's currencies, for the cost. */
  book: MoneyBook
  /** E.g. an "改这一段" button; sits on the line under the leg. */
  action?: ReactNode
  /** Shown when the cost is per person. Defaults to "每人". */
  perPerson?: ReactNode
}

/**
 * Dashed connector between two items (ui.md §6 路段): mode, duration, cost —
 * marked per person when it is — the note, "看这一段", and an optional action.
 */
export function LegConnector({ leg, book, action, perPerson = copy.ui.leg.perPerson }: LegConnectorProps) {
  const marker = leg.cost && leg.cost_per_person ? perPerson : null
  return (
    <div className="flex items-center gap-3 py-1 pl-[25px]">
      <span
        aria-hidden="true"
        className="min-h-10 w-0 flex-none self-stretch border-l-2 border-dashed border-line-strong"
      />
      <div className="flex min-w-0 flex-1 flex-col text-secondary text-ink-2">
        <span>
          {copy.ui.leg.modes[leg.mode]}
          {leg.line && ` · ${leg.line}`}
          {leg.minutes !== null && ` · ${copy.ui.leg.minutes(leg.minutes)}`}
          {leg.cost && (
            <>
              {' · '}
              <Money value={leg.cost} book={book} />
            </>
          )}
        </span>
        {leg.note && <NoteText text={leg.note} className="text-label text-ink-3" />}
        {(marker || action) && (
          <span className="flex items-center gap-3">
            {marker && <span className="text-label text-ink-3">{marker}</span>}
            {action}
          </span>
        )}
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
