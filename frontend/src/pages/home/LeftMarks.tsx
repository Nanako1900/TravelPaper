import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'
import { useTransferWrite } from '@/api/ledger'
import type { Transfer } from '@/api/types'
import { Button, Money, SectionHeading, StatusTag, useUndoToast } from '@/components/ui'
import { peopleMore } from '@/copy/peopleMore'
import type { LeftBook } from '@/features/ledger/leftBook'
import { errorText } from '@/lib/errors'

const t = peopleMore.leftBook

type Outcome = 'withdrawn' | 'gone'

/**
 * Right after leaving: my 已转 that nobody has confirmed, each with 撤回
 * (openapi cancelTransfer: a payer who left may still take back their own
 * mark, by id and version). Every other answer for a book I left is 404, so a
 * 404 here means it is already settled one way or the other: say so, do not
 * show it as an error.
 */
export function LeftMarks({ left }: { left: LeftBook }) {
  const write = useTransferWrite(left.bookId)
  const toast = useUndoToast()
  const qc = useQueryClient()
  const [outcome, setOutcome] = useState<Record<string, Outcome>>({})
  const [pending, setPending] = useState<string | null>(null)
  const book = { settle_currency: left.settle_currency, local_currency: left.local_currency }

  const withdraw = (x: Transfer) => {
    const id = x.id ?? ''
    setPending(id)
    write.mutate(
      { kind: 'cancel', transfer: x },
      {
        onSuccess: () => {
          setOutcome((o) => ({ ...o, [id]: 'withdrawn' }))
          toast.show({ message: t.withdrawnToast })
        },
        onError: (err) => {
          if (isApiError(err) && err.code === 'not_found') {
            setOutcome((o) => ({ ...o, [id]: 'gone' }))
            void qc.invalidateQueries({ queryKey: keys.books })
          } else toast.show({ message: errorText(err) })
        },
        onSettled: () => setPending(null),
      },
    )
  }

  return (
    <section aria-labelledby="left-marks-h" className="flex flex-col gap-3 px-page">
      <SectionHeading id="left-marks-h">{t.heading(left.title)}</SectionHeading>
      <p className="m-0 text-secondary text-ink-2">{t.body}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {left.marks.map((x) => {
          const to = left.names[x.to_member_id] ?? t.someone
          const done = x.id ? outcome[x.id] : undefined
          return (
            <li key={x.id} className="flex flex-col gap-2 border-b border-divider px-4 py-3 last:border-b-0">
              <div className="flex items-center justify-between gap-3">
                <span className="text-body">
                  {t.line(to)} <Money value={x.amount} book={book} className="font-semibold" />
                </span>
                {done === 'withdrawn' ? (
                  <StatusTag tone="done">{t.withdrawn}</StatusTag>
                ) : (
                  !done && <StatusTag tone="attention">{t.waiting}</StatusTag>
                )}
              </div>
              {done === 'gone' && <p className="m-0 text-secondary text-ink-3">{t.gone}</p>}
              {!done && (
                <Button
                  className="self-start"
                  aria-label={t.withdrawFor(to)}
                  busy={pending === x.id}
                  disabled={pending !== null}
                  onClick={() => withdraw(x)}
                >
                  {t.withdraw}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
