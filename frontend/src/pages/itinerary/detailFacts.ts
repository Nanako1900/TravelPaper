import type { Booking, Item, Leg, Member, Stay, Transport } from '@/api/types'
import { copy } from '@/copy'
import { itemDetail } from '@/copy/itemDetail'
import { isCompleteMapsUrl, safeHttpUrl } from '@/lib/maps'
import { formatMoney, type MoneyBook } from '@/lib/money'
import { formatClock, formatDayLabel } from '@/lib/time'

const t = itemDetail

/** One labelled line of an item's detail. Only facts that are there are made: nothing says 未填写. */
export interface Fact {
  label: string
  value: string
  /** Times and numbers: tabular figures. */
  tabular?: boolean
  /** A code someone reads out at a counter: offered to copy. */
  copyable?: boolean
}

const present = <T>(x: T | null | undefined | false | ''): x is T =>
  x !== null && x !== undefined && x !== false && x !== ''

function fact(label: string, value: string | null | undefined, extra: Partial<Fact> = {}): Fact | null {
  const v = value?.trim()
  return v ? { label, value: v, ...extra } : null
}

function dayAndTime(date: string, time: string | null, words: (t: string) => string): string {
  return time ? `${formatDayLabel(date)} ${words(formatClock(time))}` : formatDayLabel(date)
}

/** 住宿: in and out (date and time), room, guests, confirmation number. */
export function stayFacts(stay: Stay | null): Fact[] {
  if (!stay) return []
  return [
    fact(t.stay.checkIn, dayAndTime(stay.check_in_date, stay.check_in_time, t.stay.from), { tabular: true }),
    fact(t.stay.checkOut, dayAndTime(stay.check_out_date, stay.check_out_time, t.stay.until), { tabular: true }),
    fact(t.stay.room, [stay.room, stay.guests ? t.stay.guests(stay.guests) : null].filter(present).join(' · ')),
    fact(t.stay.confirmation, stay.confirmation_no, { copyable: true }),
  ].filter(present)
}

/** 交通: the service, times, seats, people, fare and the numbers for the ticket machine. */
export function transportFacts(tr: Transport | null, book: MoneyBook): Fact[] {
  if (!tr) return []
  const service = [tr.service, tr.number].filter(present).join(' ')
  return [
    fact(t.transport.service, service),
    fact(t.transport.depart, tr.depart_time && formatClock(tr.depart_time), { tabular: true }),
    fact(t.transport.arrive, tr.arrive_time && formatClock(tr.arrive_time), { tabular: true }),
    fact(t.transport.seatClass, tr.seat_class),
    fact(t.transport.pax, tr.pax > 0 ? t.transport.paxValue(tr.pax) : null),
    fact(t.transport.fare, tr.fare && `${t.transport.farePerPerson} ${formatMoney(tr.fare, book)}`, { tabular: true }),
    fact(t.transport.reservation, tr.reservation_no, { copyable: true }),
    fact(t.transport.seats, tr.seats),
    fact(t.transport.pickup, tr.pickup),
  ].filter(present)
}

/** 预订: who does it (while to do), due, free cancellation, paid, confirmation code. */
export function bookingFacts(booking: Booking, me: string, members: Member[], book: MoneyBook): Fact[] {
  const who = booking.assignee_member_id
  const owner =
    booking.status !== 'todo'
      ? null
      : who === null
        ? t.booking.unclaimed
        : who === me
          ? copy.common.you
          : (members.find((m) => m.id === who)?.name ?? null)
  return [
    fact(t.booking.owner, owner),
    fact(t.booking.due, booking.status === 'todo' && booking.due_date ? formatDayLabel(booking.due_date) : null, {
      tabular: true,
    }),
    fact(t.booking.freeCancel, booking.free_cancel_until && formatDayLabel(booking.free_cancel_until), {
      tabular: true,
    }),
    fact(t.booking.paid, booking.paid && formatMoney(booking.paid, book), { tabular: true }),
    fact(t.booking.confirmation, booking.confirmation_no, { copyable: true }),
  ].filter(present)
}

/** The booking an item belongs to: its own `booking_id`, or a booking that names the item. */
export function bookingOf(item: Item, bookings: readonly Booking[]): Booking | undefined {
  return bookings.find((b) => b.id === item.booking_id) ?? bookings.find((b) => b.item_id === item.id)
}

/** The way on to the next stop, when the day has one written down; `to` is null for that night's stay. */
export function nextLeg(item: Item, dayItems: readonly Item[], legs: readonly Leg[]): { leg: Leg; to: string } | null {
  const leg = legs.find((l) => l.from_item_id === item.id)
  if (!leg) return null
  if (leg.to_item_id === null) return { leg, to: copy.route.stayEnd }
  const next = dayItems.find((i) => i.id === leg.to_item_id)
  return next ? { leg, to: next.title } : null
}

/** The item's files and its booking's (vouchers), without repeats; the booking's first. */
export function voucherIds(item: Item, booking: Booking | undefined): string[] {
  return [...new Set([...(booking?.attachment_ids ?? []), ...item.attachment_ids])]
}

/** The main picture first, then the others in their order. */
export function orderedPhotoIds(item: Pick<Item, 'photo_ids' | 'cover_photo_id'>): string[] {
  const ids = item.photo_ids ?? []
  const main = item.cover_photo_id
  return main && ids.includes(main) ? [main, ...ids.filter((id) => id !== main)] : ids
}

/** A place's own map link (`maps_url`), only when it is a link worth opening; never built here. */
export function placeMapUrl(item: Pick<Item, 'place'>): string | null {
  const url = safeHttpUrl(item.place?.maps_url)
  return url && isCompleteMapsUrl(url) ? url : null
}

/** 记这一项的花费: 记一笔 with the item's title, people, type and booking already filled in. */
export function expensePrefill(item: Item) {
  return {
    description: item.title,
    participants: item.participant_ids,
    category: item.type,
    item_id: item.id,
    booking_id: item.booking_id,
  }
}
