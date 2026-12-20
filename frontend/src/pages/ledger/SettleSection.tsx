import type { Book, Member, Settlement, Transfer } from '@/api/types'
import { Button, ConflictNotice, Money, SectionHeading, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import { useSettled } from '@/features/ledger/useSettled'
import { useTransferActions } from './useTransferActions'
import { peopleMore } from '@/copy/peopleMore'

const t = copy.ledger.settle
const more = peopleMore.settle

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
  const settled = useSettled(book.id, settlement.settled)

  return (
    <section aria-labelledby="ledger-settle" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ledger-settle" aside={settled ? t.settled : undefined}>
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

const away = (m: Member | undefined): m is Member => m !== undefined && (!m.claimed || m.status !== 'active')
const departed = (m: Member | undefined): m is Member => m !== undefined && m.status !== 'active'

/**
 * Who may do what (openapi markTransferSent / confirmTransfer / cancelTransfer, 0.7.0; backend payments):
 * - mark: the payer; anyone when the payer has no account or is gone. To such a recipient it is done in one step.
 * - confirm: the recipient; anyone when the recipient has no account any more or is gone.
 * - take back a 已转: the payer or whoever marked it; anyone when the payer is gone.
 * - take back a one-step confirmation: only whoever marked it. The page knows the marker only while
 *   the transfer is unchanged (version 1, `updated_by_member_id`); after undo and redo it shows nothing.
 */
function RowAction({ rowKey, x, book, members, actions }: RowProps) {
  if (book.archived) return null
  const busy = actions.pendingKey === rowKey
  const from = members.find((m) => m.id === x.from_member_id)
  const to = members.find((m) => m.id === x.to_member_id)
  const me = book.me
  if (x.status === 'suggested') return <MarkAction {...{ rowKey, x, book, members, actions, from, to, busy }} />
  if (x.status === 'confirmed') {
    if (x.version !== 1 || x.updated_by_member_id !== me) return null
    return (
      <div className="flex flex-col gap-1">
        <p className="m-0 text-label text-ink-3">{more.cancelOneStepHint}</p>
        <Button
          className="self-start"
          disabled={busy}
          onClick={() => actions.run(rowKey, { kind: 'cancel', transfer: x })}
        >
          {t.cancelSent}
        </Button>
      </div>
    )
  }
  const confirmFor = x.to_member_id !== me && away(to) ? to : null
  const mine = x.from_member_id === me || x.updated_by_member_id === me
  const cancelFor = !mine && departed(from) ? from : null
  return (
    <div className="flex flex-col gap-1">
      {confirmFor && (
        <p className="m-0 text-label text-ink-3">
          {confirmFor.status === 'active'
            ? more.confirmForUnclaimedHint(confirmFor.name)
            : more.confirmForHint(confirmFor.name)}
        </p>
      )}
      {cancelFor && <p className="m-0 text-label text-ink-3">{more.cancelForHint(cancelFor.name)}</p>}
      <div className="flex flex-wrap gap-2">
        {(x.to_member_id === me || confirmFor) && (
          <Button
            variant="accent"
            disabled={busy}
            onClick={() => actions.run(rowKey, { kind: 'confirm', transfer: x, onBehalfOf: confirmFor?.name ?? null })}
          >
            {confirmFor ? more.confirmFor(confirmFor.name) : t.confirm}
          </Button>
        )}
        {(mine || cancelFor) && (
          <Button
            disabled={busy}
            onClick={() => actions.run(rowKey, { kind: 'cancel', transfer: x, onBehalfOf: cancelFor?.name ?? null })}
          >
            {cancelFor ? more.cancelFor(cancelFor.name) : t.cancelSent}
          </Button>
        )}
      </div>
    </div>
  )
}

function MarkAction({
  rowKey,
  x,
  book,
  members,
  actions,
  from,
  to,
  busy,
}: Omit<RowProps, 'name'> & { from: Member | undefined; to: Member | undefined; busy: boolean }) {
  const me = book.me
  const forOther = from !== undefined && from.id !== me && away(from)
  if (x.from_member_id !== me && !forOther)
    return <p className="m-0 text-secondary text-ink-3">{t.waitMark(nameOf(x.from_member_id, me, members))}</p>
  const write = { kind: 'mark' as const, ...x, onBehalfOf: forOther ? from.name : null }
  return (
    <div className="flex flex-col gap-1">
      {forOther && (
        <p className="m-0 text-label text-ink-3">
          {from.status === 'active' ? t.markForHint(from.name) : t.markForLeftHint(from.name)}
        </p>
      )}
      {away(to) && (
        <p className="m-0 text-label text-ink-3">
          {to.status === 'active' ? t.oneStep(to.name) : t.oneStepLeft(to.name)}
        </p>
      )}
      <Button variant="accent" className="self-start" disabled={busy} onClick={() => actions.run(rowKey, write)}>
        {forOther ? t.markFor(from.name) : t.markSent}
      </Button>
    </div>
  )
}
