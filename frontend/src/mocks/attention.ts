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
  // One per file of mine waiting in 待整理, in a book that is not archived (no subject, no date).
  if (!book.archived)
    for (const a of db.attachments) {
      if (a.book_id !== book.id || a.role !== 'inbox' || a.uploaded_by_member_id !== me) continue
      out.push({
        kind: 'inbox_pending',
        target: target('attachment', a.id),
        subject: null,
        date: null,
        actor_member_id: null,
      })
    }
  return out
}

/** Like the backend: nearest date first, undated last; then by target id. */
function byDate(a: Attention, b: Attention): number {
  if (a.date !== b.date) return a.date === null ? 1 : b.date === null ? -1 : a.date.localeCompare(b.date)
  return a.target.id.localeCompare(b.target.id)
}

/**
 * GET /me/attention, computed from the mock db: my bookings that are due
 * soon, transfers waiting for me to confirm, my AI's held changes,
 * two-person requests waiting for my yes (not my own, not about me), and
 * each file of mine waiting in 待整理.
 */
export function attentionFor(): Attention[] {
  return db.books
    .filter((b) => !b.deleted_at)
    .flatMap(forBook)
    .sort(byDate)
}
