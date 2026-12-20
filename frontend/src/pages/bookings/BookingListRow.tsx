import type { BookingWriteKind } from '@/api/bookings'
import type { Booking, DateString, Member } from '@/api/types'
import { Button, ConflictNotice, NoteText, StatusTag, type StatusTone } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import type { MoneyBook } from '@/lib/money'
import { deadlineLines } from './deadline'
import { conflictSummary, memberName, ownerLine, paidLine } from './describe'
import type { Conflict } from '@/features/bookings/useBookingRowActions'

const t = copy.bookings

const statusTone: Record<Booking['status'], StatusTone> = { todo: 'attention', booked: 'done', dropped: 'neutral' }

interface BookingListRowProps {
  booking: Booking
  /** Its currencies decide how amounts are written. */
  book: MoneyBook
  me: string
  members: Member[]
  today: DateString
  readOnly: boolean
  busy: boolean
  /** Which write is on the way for this row, to mark its button. */
  pendingKind?: BookingWriteKind
  conflict: Conflict | null
  onClaim: () => void
  onMarkBooked: () => void
  onEdit: () => void
  /** 传凭证 / 凭证 · N: the booking's files. */
  onVoucher: () => void
  onUseTheirs: () => void
  onUseMine: () => void
}

/** One row of 预订清单: what, who, deadlines in words, status, and its actions. */
export function BookingListRow({
  booking: b,
  book,
  me,
  members,
  today,
  readOnly,
  busy,
  pendingKind,
  conflict,
  onClaim,
  onMarkBooked,
  onEdit,
  onVoucher,
  onUseTheirs,
  onUseMine,
}: BookingListRowProps) {
  const paid = paidLine(b, book)
  const theirs = conflict?.theirs
  const vouchers = b.attachment_ids?.length ?? 0
  return (
    <li className="flex flex-col gap-2.5 border-b border-divider px-4 py-3.5 last:border-b-0">
      <div className="flex items-start gap-3">
        <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
          <span className={cn('text-body font-semibold', b.status === 'dropped' && 'text-ink-3')}>{b.title}</span>
          <span className="text-label text-ink-3">{ownerLine(b, me, members)}</span>
          {deadlineLines(b, today).map((line) => (
            <span
              key={line.kind}
              className={cn('tabular text-label', line.urgent ? 'font-semibold text-attention' : 'text-ink-3')}
            >
              {line.text}
            </span>
          ))}
          {paid && <span className="tabular text-label text-ink-3">{paid}</span>}
          {b.note && <NoteText text={b.note} className="text-label text-ink-3" />}
        </div>
        <StatusTag tone={statusTone[b.status]}>{t.status[b.status]}</StatusTag>
      </div>
      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          {b.status === 'todo' && b.assignee_member_id === null && (
            <Button variant="accent-outline" disabled={busy} busy={pendingKind === 'claim'} onClick={onClaim}>
              {t.actions.claim}
            </Button>
          )}
          {b.status === 'todo' && b.assignee_member_id === me && (
            <Button disabled={busy} busy={pendingKind === 'mark-booked'} onClick={onMarkBooked}>
              {t.actions.markBooked}
            </Button>
          )}
          <Button variant="link" className="ml-auto px-2" aria-label={t.voucher.label(b.title)} onClick={onVoucher}>
            {vouchers > 0 ? t.voucher.count(vouchers) : t.voucher.add}
          </Button>
          <Button variant="link" className="px-2" aria-label={t.actions.more(b.title)} onClick={onEdit}>
            {t.actions.moreShort}
          </Button>
        </div>
      )}
      {conflict && theirs && (
        <ConflictNotice
          by={memberName(theirs.updated_by_member_id, me, members)}
          theirs={conflictSummary(theirs, me, members)}
          onUseTheirs={onUseTheirs}
          onUseMine={onUseMine}
          mineLabel={t.anyway[conflict.action]}
          busy={busy}
        />
      )}
    </li>
  )
}
