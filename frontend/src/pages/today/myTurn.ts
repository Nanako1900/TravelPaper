import type { Booking } from '@/api/types'

/**
 * "轮到你" (product design §5.2): to-do bookings assigned to me or to nobody.
 * Bookings in `keep` stay listed even after they stop qualifying, so a row the
 * user just acted on does not jump away from under their finger.
 * Sorted by due date (undated last), then title — never by assignee, so a
 * row keeps its place when it is claimed.
 */
export function myTurn(bookings: Booking[], me: string, keep: ReadonlySet<string> = new Set()): Booking[] {
  return bookings
    .filter(
      (b) => keep.has(b.id) || (b.status === 'todo' && (b.assignee_member_id === me || b.assignee_member_id === null)),
    )

    .sort((a, b) => (a.due_date ?? '9999').localeCompare(b.due_date ?? '9999') || a.title.localeCompare(b.title))
}
