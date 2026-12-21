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
  // An item with options and none chosen, whose deadline is past or within three days (openapi Attention).
  for (const i of db.items) {
    if (i.book_id !== book.id || !i.undecided || !i.decide_by || addDays(i.decide_by, -3) > today) continue
    out.push({
      kind: 'decision_due',
      target: target('item', i.id),
      subject: i.title,
      date: i.decide_by,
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
  // One per book for my files waiting in 待整理, with how many, pointing at the newest (openapi 0.7.0);
  // none when there are none or the book is archived (no subject, no date).
  const pending = book.archived
    ? []
    : db.attachments
        .filter((a) => a.book_id === book.id && a.role === 'inbox' && a.uploaded_by_member_id === me)
        .sort((a, b) => (b.created_at ?? '').localeCompare(a.created_at ?? '') || b.id.localeCompare(a.id))
  const newest = pending[0]
  if (newest)
    out.push({
      kind: 'inbox_pending',
      count: pending.length,
      target: target('attachment', newest.id),
      subject: null,
      date: null,
      actor_member_id: null,
    })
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
 * how many files of mine wait in 待整理 in each book. Only books I am still
 * in; `bookId` keeps one book (openapi AttentionBook), before paging.
 */
export function attentionFor(bookId?: string): Attention[] {
  const mine = (b: { me: string }) =>
    db.members.find((m) => m.id === b.me)?.status !== 'left' &&
    db.members.find((m) => m.id === b.me)?.status !== 'removed'
  return db.books
    .filter((b) => !b.deleted_at && mine(b) && (bookId === undefined || b.id === bookId))
    .flatMap(forBook)
    .sort(byDate)
}
