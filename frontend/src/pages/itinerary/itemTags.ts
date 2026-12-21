import type { Booking, Item, Member } from '@/api/types'
import type { StatusTone } from '@/components/ui'
import { copy } from '@/copy'
import { candidates as c } from '@/copy/candidates'
import { formatMonthDay } from '@/lib/time'

const t = copy.itinerary.tags

export interface Tag {
  tone: StatusTone
  text: string
}

/** The booking state of an item, in words (ui.md §3: amber = to do, green = done). */
export function bookingTag(item: Item, booking: Booking | undefined, me: string, members: Member[]): Tag | null {
  if (booking) {
    if (booking.status === 'booked') return { tone: 'done', text: t.booked }
    if (booking.status === 'dropped') return { tone: 'neutral', text: t.dropped }
    const who = booking.assignee_member_id
    if (who === null) return { tone: 'attention', text: t.todoUnclaimed }
    if (who === me) return { tone: 'attention', text: t.todoMine }
    const name = members.find((m) => m.id === who)?.name
    return { tone: 'attention', text: name ? t.todoBy(name) : t.todo }
  }
  return item.needs_booking ? { tone: 'attention', text: t.todo } : null
}

/** "只有 阿树、团团 去" when not everyone goes; null when everyone does. */
export function whoTag(item: Item, members: Member[]): Tag | null {
  if (item.participant_ids.length === 0) return null
  const active = members.filter((m) => m.status === 'active')
  if (active.every((m) => item.participant_ids.includes(m.id))) return null
  const names = members.filter((m) => item.participant_ids.includes(m.id)).map((m) => m.name)
  return names.length > 0 ? { tone: 'neutral', text: t.who(names.join(copy.itinerary.nameSep)) } : null
}

/**
 * "待定 · 3 个备选 · 12/30前决定" for an item still being decided; null once
 * chosen or without options. `today` (the book's) says when the day is past.
 */
export function undecidedTag(item: Item, today: string | null): Tag | null {
  if (!item.undecided || !item.candidates) return null
  const parts = [c.tag(item.candidates.length)]
  const by = item.decide_by
  if (by) parts.push(today && by < today ? c.overdue(formatMonthDay(by)) : c.by(formatMonthDay(by)))
  return { tone: 'attention', text: parts.join(c.sep) }
}

/** `bookingsKnown: false` while the bookings are still loading: no booking tag yet rather than a wrong 待订. */
export function itemTags(
  item: Item,
  booking: Booking | undefined,
  me: string,
  members: Member[],
  bookingsKnown = true,
  today: string | null = null,
): Tag[] {
  const tags = [
    undecidedTag(item, today),
    bookingsKnown ? bookingTag(item, booking, me, members) : null,
    whoTag(item, members),
  ]
  if (item.highlight) tags.push({ tone: 'neutral', text: t.highlight })
  return tags.filter((x): x is Tag => x !== null)
}
