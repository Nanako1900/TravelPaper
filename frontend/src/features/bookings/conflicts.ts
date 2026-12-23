import type { BookingWrite, BookingWriteKind } from '@/api/bookings'
import type { Booking } from '@/api/types'

export interface Conflict {
  action: BookingWriteKind
  write: BookingWrite
  /** The booking as it is stored now. */
  theirs: Booking
  /** Who changed it first. Stays when I save something else on top of `theirs`. */
  by: string | null
}

/** What a write sets. */
function fieldsOf(w: BookingWrite): string[] {
  switch (w.kind) {
    case 'edit':
      return Object.keys(w.patch)
    case 'claim':
    case 'unclaim':
      return ['assignee_member_id']
    case 'mark-booked':
      return ['status', ...Object.keys(w.body ?? {})]
    case 'drop':
    case 'reopen':
      return ['status']
    case 'delete':
      return ['deleted']
  }
}

/** The waiting writes without what `latest` sets too: the last thing I asked for is what I want. */
function without(waiting: readonly Conflict[], latest: BookingWrite): Conflict[] {
  const set = fieldsOf(latest)
  return waiting.flatMap((c) => {
    if (c.write.kind !== 'edit') return fieldsOf(c.write).some((k) => set.includes(k)) ? [] : [c]
    const patch = Object.fromEntries(Object.entries(c.write.patch).filter(([k]) => !set.includes(k)))
    return Object.keys(patch).length > 0 ? [{ ...c, write: { kind: 'edit', patch } }] : []
  })
}

/** `write` was refused too: it waits first in line, and edits wait as one. */
export function afterConflict(waiting: readonly Conflict[], write: BookingWrite, current: Booking): Conflict[] {
  const rest = without(waiting, write).map((c) => ({ ...c, theirs: current, by: current.updated_by_member_id }))
  const edit = rest.find((c) => c.write.kind === 'edit')
  const both: BookingWrite =
    write.kind === 'edit' && edit?.write.kind === 'edit'
      ? { kind: 'edit', patch: { ...edit.write.patch, ...write.patch } }
      : write
  const first: Conflict = { action: write.kind, write: both, theirs: current, by: current.updated_by_member_id }
  return [first, ...rest.filter((c) => write.kind !== 'edit' || c !== edit)]
}

/** `write` was saved: what else waits is now measured against `saved` (null = deleted). */
export function afterSaved(waiting: readonly Conflict[], write: BookingWrite, saved: Booking | null): Conflict[] {
  return saved ? without(waiting, write).map((c) => ({ ...c, theirs: saved })) : []
}
