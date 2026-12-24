import type { Attention, Book } from '@/api/types'
import { addDays, todayIn } from '@/lib/time'
import { db } from './db'

/** Reminders with a date show from this many days before it, that day included (api.md 提醒). */
const SOON_DAYS = 3
/** `transfer_received` stays this long. */
const RECEIVED_MS = 7 * 86_400_000

const targetIn = (book: Book) => (type: Attention['target']['type'], id: string) => ({ book_id: book.id, type, id })

/**
 * Who gets a reminder meant for `assignee`: that person when they are here
 * and have logged in; otherwise everyone, with `assignee_member_id` saying
 * who it was meant for (null: nobody). Null when it is not for me.
 */
function assigned(a: Attention, assignee: string | null, me: string): Attention | null {
  if (assignee === me) return a
  const m = db.members.find((x) => x.id === assignee)
  if (m?.claimed && m.status === 'active') return null
  return { ...a, assignee_member_id: assignee }
}

/** Bookings and choices with a date coming up; none once the trip is over. `sale_opens` needs the rules data: not mocked. */
function upcoming(book: Book): Attention[] {
  const target = targetIn(book)
  const today = todayIn(book.timezone)
  const last = addDays(today, SOON_DAYS)
  if (book.end_date < today) return []
  const out: (Attention | null)[] = []
  for (const b of db.bookings) {
    if (b.book_id !== book.id) continue
    const base = { target: target('booking', b.id), subject: b.title, actor_member_id: null }
    if (b.status === 'todo' && b.due_date && b.due_date <= last) {
      const due: Attention = { ...base, kind: 'booking_due', date: b.due_date, overdue: b.due_date < today }
      out.push(assigned(due, b.assignee_member_id, book.me))
    }
    if (b.status === 'booked' && b.free_cancel_until && b.free_cancel_until >= today && b.free_cancel_until <= last)
      out.push(assigned({ ...base, kind: 'free_cancel_due', date: b.free_cancel_until }, b.assignee_member_id, book.me))
  }
  // An item with options and none chosen, until its day is over.
  for (const i of db.items) {
    if (i.book_id !== book.id || !i.undecided || !i.decide_by || i.decide_by > last || i.date < today) continue
    out.push({
      kind: 'decision_due',
      target: target('item', i.id),
      subject: i.title,
      date: i.decide_by,
      actor_member_id: null,
    })
  }
  return out.filter((a) => a !== null)
}

function aboutTransfers(book: Book): Attention[] {
  const out: (Attention | null)[] = []
  for (const t of db.transfers) {
    if (t.book_id !== book.id) continue
    const base = { target: targetIn(book)('transfer', t.id), subject: null, date: null }
    if (t.status === 'sent')
      out.push(
        assigned(
          { ...base, kind: 'transfer_to_confirm', actor_member_id: t.updated_by_member_id },
          t.to_member_id,
          book.me,
        ),
      )
    // Only when the recipient confirmed it, not someone for them.
    const received = t.status === 'confirmed' && t.updated_by_member_id === t.to_member_id
    if (received && t.from_member_id === book.me && Date.now() - Date.parse(t.updated_at) < RECEIVED_MS)
      out.push({ ...base, kind: 'transfer_received', actor_member_id: t.to_member_id })
  }
  return out.filter((a) => a !== null)
}

function forBook(book: Book): Attention[] {
  if (book.archived) return []
  const me = book.me
  const target = targetIn(book)
  const out: Attention[] = [...upcoming(book), ...aboutTransfers(book)]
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
  // none when there are none (no subject, no date).
  const pending = db.attachments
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
 * GET /me/attention, computed from the mock db: bookings and choices that are
 * due soon or overdue, transfers waiting for me to confirm, payments of mine
 * that arrived, my AI's held changes,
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
