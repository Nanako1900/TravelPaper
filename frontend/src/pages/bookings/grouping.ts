import type { Booking } from '@/api/types'

/**
 * 预订清单 groups (product design §5.2): first what is yours or unclaimed, then
 * what others hold, then what is done or dropped.
 */
export type GroupKey = 'yours' | 'others' | 'closed'

export const GROUP_ORDER: readonly GroupKey[] = ['yours', 'others', 'closed']

export function groupOf(b: Booking, me: string): GroupKey {
  if (b.status !== 'todo') return 'closed'
  return b.assignee_member_id === null || b.assignee_member_id === me ? 'yours' : 'others'
}

const STATUS_RANK: Record<Booking['status'], number> = { todo: 0, booked: 1, dropped: 2 }

/** By status (to do, booked, dropped), then latest booking day (undated last), then title. */
export function compareBookings(a: Booking, b: Booking): number {
  return (
    STATUS_RANK[a.status] - STATUS_RANK[b.status] ||
    (a.due_date ?? '9999').localeCompare(b.due_date ?? '9999') ||
    a.title.localeCompare(b.title)
  )
}

/**
 * Split and sort. A booking in `pinned` stays in the group it is pinned to, so
 * a row the user just acted on does not jump away from under their finger.
 */
export function groupBookings(
  list: Booking[],
  me: string,
  pinned: ReadonlyMap<string, GroupKey> = new Map(),
): Record<GroupKey, Booking[]> {
  const groups: Record<GroupKey, Booking[]> = { yours: [], others: [], closed: [] }
  for (const b of list) groups[pinned.get(b.id) ?? groupOf(b, me)].push(b)
  for (const key of GROUP_ORDER) groups[key].sort(compareBookings)
  return groups
}
