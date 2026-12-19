import type { Book, Member, Settlement, Transfer } from '@/api/types'
import { Button, ConflictNotice, Money, SectionHeading, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { useTransferActions } from './useTransferActions'

const t = copy.ledger.settle

interface Props {
  book: Book
  members: Member[]
  settlement: Settlement
}

const keyOf = (x: Transfer, i: number) => x.id ?? `suggested-${i}-${x.from_member_id}-${x.to_member_id}`

/**
 * 怎么结清 (product design §6.4): the fewest transfers, then the ones already
 * marked. The payer marks 已转, the recipient confirms; to a name nobody has
 * claimed, the payer's mark is the whole thing.
 */
export function SettleSection({ book, members, settlement }: Props) {
  const actions = useTransferActions(book.id)
  const suggested = settlement.transfers.filter((x) => x.status === 'suggested')
  const marked = settlement.transfers.filter((x) => x.status !== 'suggested')
  const name = (id: string) => nameOf(id, book.me, members)

  return (
    <section aria-labelledby="ledger-settle" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ledger-settle" aside={settlement.settled ? t.settled : undefined}>
        {t.heading}
      </SectionHeading>
      {suggested.length === 0 && marked.length === 0 && <p className="m-0 text-secondary text-ink-2">{t.none}</p>}
      {suggested.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {suggested.map((x, i) => (
            <TransferRow key={keyOf(x, i)} rowKey={keyOf(x, i)} x={x} {...{ book, members, actions, name }} />
          ))}
        </ul>
      )}
      {marked.length > 0 && (
        <>
          <h3 className="m-0 text-secondary font-semibold text-ink-2">{t.marked}</h3>
          <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
            {marked.map((x, i) => (
              <TransferRow key={keyOf(x, i)} rowKey={keyOf(x, i)} x={x} {...{ book, members, actions, name }} />
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

interface RowProps {
  rowKey: string
  x: Transfer
  book: Book
  members: Member[]
  actions: ReturnType<typeof useTransferActions>
  name: (id: string) => string
}

function TransferRow({ rowKey, x, book, members, actions, name }: RowProps) {
  const conflict = actions.conflict?.key === rowKey ? actions.conflict : null
  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3 last:border-b-0">
      <div className="flex items-center justify-between gap-3">
        <span className="text-body">
          {t.line(name(x.from_member_id), name(x.to_member_id))}{' '}
          <Money value={x.amount} book={book} className="font-semibold" />
        </span>
        <RowStatus x={x} name={name} />
      </div>
      <RowAction rowKey={rowKey} x={x} book={book} members={members} actions={actions} name={name} />
      {conflict && (
        <ConflictNotice
          by={nameOf(conflict.theirs.to_member_id, book.me, members)}
          theirs={t.theirs(conflict.theirs.status === 'confirmed' ? t.confirmed : t.sent)}
          onUseTheirs={actions.useTheirs}
          onUseMine={actions.useMine}
          mineLabel={conflict.write.kind === 'cancel' ? t.cancelAnyway : t.confirmAnyway}
          busy={actions.pendingKey !== null}
        />
      )}
    </li>
  )
}

function RowStatus({ x, name }: { x: Transfer; name: (id: string) => string }) {
  if (x.status === 'confirmed') return <StatusTag tone="done">{t.confirmed}</StatusTag>
  if (x.status === 'sent') return <StatusTag tone="attention">{t.waitConfirm(name(x.to_member_id))}</StatusTag>
  return null
}

function RowAction({ rowKey, x, book, members, actions }: RowProps) {
  if (book.archived) return null
  const busy = actions.pendingKey === rowKey
  const from = members.find((m) => m.id === x.from_member_id)
  const to = members.find((m) => m.id === x.to_member_id)
  const me = book.me
  // The payer marks it; for a name nobody has claimed, anyone may mark it on their behalf.
  const forOther = from !== undefined && !from.claimed && from.id !== me
  const mayMark = x.from_member_id === me || forOther
  if (x.status === 'suggested') {
    if (!mayMark)
      return <p className="m-0 text-secondary text-ink-3">{t.waitMark(nameOf(x.from_member_id, me, members))}</p>
    const write = { kind: 'mark' as const, ...x, onBehalfOf: forOther ? from.name : null }
    return (
      <div className="flex flex-col gap-1">
        {forOther && <p className="m-0 text-label text-ink-3">{t.markForHint(from.name)}</p>}
        {to && !to.claimed && <p className="m-0 text-label text-ink-3">{t.oneStep(to.name)}</p>}
        <Button variant="accent" className="self-start" disabled={busy} onClick={() => actions.run(rowKey, write)}>
          {forOther ? t.markFor(from.name) : t.markSent}
        </Button>
      </div>
    )
  }
  if (x.status !== 'sent') return null
  return (
    <div className="flex flex-wrap gap-2">
      {x.to_member_id === me && (
        <Button variant="accent" disabled={busy} onClick={() => actions.run(rowKey, { kind: 'confirm', transfer: x })}>
          {t.confirm}
        </Button>
      )}
      {mayMark && (
        <Button disabled={busy} onClick={() => actions.run(rowKey, { kind: 'cancel', transfer: x })}>
          {t.cancelSent}
        </Button>
      )}
    </div>
  )
}
