import type { BookingWriteKind } from '@/api/bookings'
import type { Booking, Member } from '@/api/types'
import { Button, ConflictNotice, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { formatMonthDay } from '@/lib/time'
import type { Conflict } from '@/features/bookings/useBookingRowActions'

const t = copy.today.bookings

interface BookingRowProps {
  booking: Booking
  me: string
  members: Member[]
  readOnly: boolean
  busy: boolean
  /** Which write is on the way for this row, to mark its button. */
  pendingKind?: BookingWriteKind
  conflict: Conflict | null
  onAction: (b: Booking, action: 'claim' | 'mark-booked') => void
  onUseTheirs: () => void
  onUseMine: () => void
}

function who(id: string | null, me: string, members: Member[]): string | null {
  if (!id) return null
  if (id === me) return copy.common.you
  return members.find((m) => m.id === id)?.name ?? null
}

function metaLine(b: Booking, me: string, members: Member[]): string {
  const name = who(b.assignee_member_id, me, members)
  if (b.status === 'booked') return `${t.bookedBy(name ?? '')} · ${t.recordHint}`
  const owner = b.assignee_member_id === null ? t.unclaimed : b.assignee_member_id === me ? t.mine : t.by(name ?? '')
  const parts = [owner, b.due_date ? t.dueBy(formatMonthDay(b.due_date)) : null, b.note]
  return parts.filter(Boolean).join(' · ')
}

export function BookingRow({
  booking: b,
  me,
  members,
  readOnly,
  busy,
  pendingKind,
  conflict,
  onAction,
  onUseTheirs,
  onUseMine,
}: BookingRowProps) {
  const mine = b.assignee_member_id === me
  const theirsName = conflict ? who(conflict.theirs.assignee_member_id, me, members) : null
  return (
    <li className="flex flex-col gap-2.5 border-b border-divider px-4 py-3.5 last:border-b-0">
      <div className="flex items-center gap-3">
        <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
          <span className="text-body font-semibold">{b.title}</span>
          <span className="text-label text-ink-3">{metaLine(b, me, members)}</span>
        </div>
        {b.status === 'booked' && <StatusTag tone="done">{t.booked}</StatusTag>}
        {!readOnly && b.status === 'todo' && b.assignee_member_id === null && (
          <Button
            variant="accent-outline"
            disabled={busy}
            busy={pendingKind === 'claim'}
            onClick={() => onAction(b, 'claim')}
          >
            {t.claim}
          </Button>
        )}
        {!readOnly && b.status === 'todo' && mine && (
          <Button disabled={busy} busy={pendingKind === 'mark-booked'} onClick={() => onAction(b, 'mark-booked')}>
            {t.markBooked}
          </Button>
        )}
      </div>
      {conflict && (
        <ConflictNotice
          by={theirsName}
          theirs={metaLine(conflict.theirs, me, members)}
          onUseTheirs={onUseTheirs}
          onUseMine={onUseMine}
          mineLabel={conflict.action === 'claim' ? t.claimAnyway : t.markAnyway}
          busy={busy}
        />
      )}
    </li>
  )
}
