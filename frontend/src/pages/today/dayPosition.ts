import type { Booking, Id, Item, ItemTime, Leg } from '@/api/types'

const startOf = (t: ItemTime): string | null => (t.kind === 'exact' || t.kind === 'range' ? t.start : null)
const endOf = (t: ItemTime): string | null => (t.kind === 'range' ? t.end : null)

export interface DayPosition {
  /** The item under way: the last one that has started (a range that has ended is over). */
  currentId: Id | null
  /** The first item that starts after now. */
  nextId: Id | null
}

/**
 * Where we are in today's plan (product design §5.1 "路上那几天，当前这一项和
 * 下一项会高亮"). `clock` is the time at the destination, `HH:MM`. Items
 * without a clock time are never current or next: we cannot tell.
 */
export function nowAndNext(items: Item[], clock: string): DayPosition {
  let current: Item | null = null
  for (const item of items) {
    const start = startOf(item.time)
    if (start !== null && start <= clock) current = item
  }
  const next = items.find((i) => {
    const start = startOf(i.time)
    return start !== null && start > clock
  })
  const end = current ? endOf(current.time) : null
  const over = end !== null && end <= clock
  return { currentId: current && !over ? current.id : null, nextId: next?.id ?? null }
}

/** The leg that leads to `item`: from the item before it, or from the stay for the day's first item. */
export function legTo(legs: Leg[], items: Item[], itemId: Id): Leg | null {
  const direct = legs.find((l) => l.to_item_id === itemId)
  if (direct) return direct
  return items[0]?.id === itemId ? (legs.find((l) => l.from_item_id === null && l.to_item_id === itemId) ?? null) : null
}

/**
 * Bookings to have at hand today: those of today's items, in the order of
 * the day, without tonight's stay (it has its own card) and without dropped ones.
 */
export function todaysBookings(bookings: Booking[], items: Item[], stayItemId: Id | null): Booking[] {
  const order = new Map(items.map((i, n) => [i.id, n]))
  return bookings
    .filter((b) => b.item_id !== null && order.has(b.item_id) && b.item_id !== stayItemId && b.status !== 'dropped')
    .sort((a, b) => (order.get(a.item_id ?? '') ?? 0) - (order.get(b.item_id ?? '') ?? 0))
}

/** The booking of tonight's stay, if it has one. */
export function stayBooking(bookings: Booking[], stayItemId: Id | null): Booking | null {
  if (!stayItemId) return null
  return bookings.find((b) => b.item_id === stayItemId && b.status !== 'dropped') ?? null
}
