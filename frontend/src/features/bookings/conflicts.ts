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
      // 记到账本 left off is not sent, but it is an answer; an amount or number left empty is not.
      return ['status', 'record_expense', ...Object.keys(w.body ?? {})]
    case 'drop':
    case 'reopen':
      return ['status']
    case 'delete':
      return ['deleted']
  }
}

const omit = <T extends object>(o: T, keys: readonly string[]): Partial<T> =>
  Object.fromEntries(Object.entries(o).filter(([k]) => !keys.includes(k))) as Partial<T>

/** What is left to ask for of `w` once `later` was asked for: the last word on each field counts. null = nothing. */
function without(w: BookingWrite, later: BookingWrite): BookingWrite | null {
  const set = fieldsOf(later)
  if (w.kind === 'edit') {
    const patch = omit(w.patch, set)
    return Object.keys(patch).length > 0 ? { kind: 'edit', patch } : null
  }
  if (w.kind === 'mark-booked') {
    const body = omit(w.body ?? {}, set)
    if (later.kind !== 'drop' && later.kind !== 'reopen') return { kind: 'mark-booked', body }
    // Not booked any more: what I filled in with it can only wait as an edit.
    return without({ kind: 'edit', patch: omit(body, ['record_expense']) }, later)
  }
  return fieldsOf(w).some((k) => set.includes(k)) ? null : w
}

/** 标为已订 with nothing left to do: it is booked, and 记到账本 is done too when that was asked for. */
function isDone(w: BookingWrite, now: Booking): boolean {
  if (w.kind !== 'mark-booked' || now.status !== 'booked') return false
  return Object.keys(omit(w.body ?? {}, now.expense_id ? ['record_expense'] : [])).length === 0
}

/** What still waits after `later`, measured against the booking as it is `now`. */
function remaining(waiting: readonly Conflict[], later: BookingWrite, now: Booking): Conflict[] {
  return waiting.flatMap((c) => {
    const write = without(c.write, later)
    return write && !isDone(write, now) ? [{ ...c, action: write.kind, write, theirs: now }] : []
  })
}

/** Two writes of one kind as one, the newer one's word first. null = they are asked about one by one. */
function together(newer: BookingWrite, older: BookingWrite): BookingWrite | null {
  if (newer.kind === 'edit' && older.kind === 'edit') return { kind: 'edit', patch: { ...older.patch, ...newer.patch } }
  if (newer.kind === 'mark-booked' && older.kind === 'mark-booked')
    return { kind: 'mark-booked', body: { ...older.body, ...newer.body } }
  return null
}

/** `write` was refused too: it waits first in line, and writes of its kind wait as one. */
export function afterConflict(waiting: readonly Conflict[], write: BookingWrite, current: Booking): Conflict[] {
  const by = current.updated_by_member_id
  let first = write
  const rest = remaining(waiting, write, current).filter((c) => {
    const both = together(first, c.write)
    if (both) first = both
    return !both
  })
  return [{ action: first.kind, write: first, theirs: current, by }, ...rest.map((c) => ({ ...c, by }))]
}

/**
 * `write` was saved: what else waits is now measured against `saved`. After a
 * delete that is the booking as it was deleted: 撤回 brings it back.
 */
export function afterSaved(waiting: readonly Conflict[], write: BookingWrite, saved: Booking): Conflict[] {
  return remaining(waiting, write, saved)
}

/**
 * A waiting write as it goes out onto `now`: 记到账本 only when there is an
 * amount to record, and not when the booking is in the ledger already.
 */
export function toSend(w: BookingWrite, now: Booking): BookingWrite {
  if (w.kind !== 'mark-booked' || !w.body?.record_expense) return w
  const paid = w.body.paid === undefined ? now.paid : w.body.paid
  return paid && paid.amount > 0 && !now.expense_id ? w : { ...w, body: omit(w.body, ['record_expense']) }
}
