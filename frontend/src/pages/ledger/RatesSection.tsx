import { useState } from 'react'
import type { Book, Member, Rate, RateTable } from '@/api/types'
import { Button, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { useUndo } from '@/features/ledger/useUndo'
import { formatTimestamp } from '@/lib/time'
import { RateSheet } from './RateSheet'

const t = copy.ledger.rates

interface Props {
  book: Book
  members: Member[]
  table: RateTable
}

/** 汇率 (product design §6.3): one agreed rate per currency, anyone may change it; missing ones called out. */
export function RatesSection({ book, members, table }: Props) {
  const undo = useUndo(book.id)
  const [editing, setEditing] = useState<{ currency: string; current: Rate | null } | null>(null)
  const readOnly = book.archived
  const settle = table.settle_currency
  return (
    <section aria-labelledby="ledger-rates-heading" id="ledger-rates" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ledger-rates-heading">{t.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.intro(settle)}</p>
      {table.rates.length === 0 && table.missing.length === 0 && (
        <p className="m-0 text-secondary text-ink-2">{t.none}</p>
      )}
      {(table.rates.length > 0 || table.missing.length > 0) && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {table.rates.map((r) => (
            <li key={r.currency} className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="text-body font-semibold tabular">{t.line(r.currency, r.rate, settle)}</span>
                <span className="text-label text-ink-3">
                  {t.by(nameOf(r.updated_by_member_id, book.me, members), formatTimestamp(r.updated_at, book.timezone))}
                </span>
              </div>
              {!readOnly && (
                <Button
                  aria-label={t.edit(r.currency)}
                  onClick={() => setEditing({ currency: r.currency, current: r })}
                >
                  {t.editShort}
                </Button>
              )}
            </li>
          ))}
          {table.missing.map((c) => (
            <li
              key={c}
              className="flex flex-col gap-2 border-b border-divider bg-attention-faint px-4 py-3 last:border-b-0"
            >
              <p className="m-0 text-secondary text-attention">{t.missing(c)}</p>
              {!readOnly && (
                <Button className="self-start" onClick={() => setEditing({ currency: c, current: null })}>
                  {t.add(c)}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {editing && (
        <RateSheet
          book={book}
          members={members}
          currency={editing.currency}
          current={editing.current}
          undo={undo}
          onClose={() => setEditing(null)}
        />
      )}
    </section>
  )
}
