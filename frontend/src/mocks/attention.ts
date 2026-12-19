import type { Attention, Book } from '@/api/types'
import { addDays, todayIn } from '@/lib/time'
import { db } from './db'

/** "快到期" for a booking: within this many days of its last day (product design §4.4). */
const DUE_SOON_DAYS = 7

function forBook(book: Book): Attention[] {
  const me = book.me
  const out: Attention[] = []
  const target = (type: Attention['target']['type'], id: string) => ({ book_id: book.id, type, id })
  const today = todayIn(book.timezone)
  for (const b of db.bookings) {
    if (b.book_id !== book.id || b.status !== 'todo' || b.assignee_member_id !== me || !b.due_date) continue
    if (addDays(b.due_date, -DUE_SOON_DAYS) <= today)
      out.push({
        kind: 'booking_due',
        target: target('booking', b.id),
        subject: b.title,
        date: b.due_date,
        actor_member_id: null,
      })
  }
  for (const t of db.transfers) {
    if (t.book_id === book.id && t.status === 'sent' && t.to_member_id === me)
      out.push({
        kind: 'transfer_to_confirm',
        target: target('transfer', t.id),
        subject: null,
        date: null,
        actor_member_id: t.from_member_id,
      })
  }
  for (const cs of db.changeSets) {
    if (cs.book_id === book.id && cs.status === 'held' && cs.actor.member_id === me)
      out.push({
        kind: 'held_change_set',
        target: target('change_set', cs.id),
        subject: cs.summary,
        date: null,
        actor_member_id: me,
      })
  }
  const deletion = book.pending_deletion
  if (deletion && deletion.requested_by_member_id !== me)
    out.push({
      kind: 'approval_needed',
      target: target('book', book.id),
      subject: book.title,
      date: null,
      actor_member_id: deletion.requested_by_member_id,
    })
  for (const m of db.members) {
    const removal = m.pending_removal
    if (m.book_id !== book.id || !removal || removal.requested_by_member_id === me || m.id === me) continue
    out.push({
      kind: 'approval_needed',
      target: target('member', m.id),
      subject: m.name,
      date: null,
      actor_member_id: removal.requested_by_member_id,
    })
  }
  return out
}

/**
 * GET /me/attention, computed from the mock db: my bookings that are due
 * soon, transfers waiting for me to confirm, my AI's held changes, and
 * two-person requests waiting for my yes (not my own, not about me).
 */
export function attentionFor(): Attention[] {
  return db.books.filter((b) => !b.deleted_at).flatMap(forBook)
}
