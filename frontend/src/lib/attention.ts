import type { Attention } from '@/api/types'
import { routes } from '@/app/paths'
import { copy } from '@/copy'
import { formatMonthDay } from './time'

const t = copy.attention

/** A 提醒 as the page lists it. */
export type AttentionLine = Attention

/**
 * The server sends one `inbox_pending` per book, with `count` (openapi
 * 0.7.0). Should it ever send several for one book (an answer kept from an
 * older version), they become one line, where the first one was, with the
 * counts added up.
 */
export function mergeAttention(items: Attention[]): AttentionLine[] {
  const out: AttentionLine[] = []
  const inbox = new Map<string, AttentionLine>()
  for (const a of items) {
    if (a.kind !== 'inbox_pending') {
      out.push(a)
      continue
    }
    const seen = inbox.get(a.target.book_id)
    if (seen) seen.count = (seen.count ?? 1) + (a.count ?? 1)
    else {
      const line = { ...a, count: a.count ?? 1 }
      inbox.set(a.target.book_id, line)
      out.push(line)
    }
  }
  return out
}

type NameOf = (memberId: string) => string | null

/** Says who a reminder sent to everyone was meant for (`assignee_member_id`); others stay as they are. */
function withAssignee(text: string, a: AttentionLine, nameOf: NameOf): string {
  if (a.assignee_member_id === undefined) return text
  if (a.assignee_member_id === null) return t.unclaimed(text)
  return t.reassigned(text, nameOf(a.assignee_member_id) ?? t.someoneElse)
}

/**
 * One 提醒 in words, or null for a kind this version does not know (leave it
 * out). `nameOf` turns a member id into a name (or 你), null when unknown.
 */
export function attentionText(a: AttentionLine, nameOf: NameOf): string | null {
  const subject = a.subject ?? t.untitled
  const date = a.date ? formatMonthDay(a.date) : null
  const who = (a.actor_member_id && nameOf(a.actor_member_id)) || t.someone
  switch (a.kind) {
    case 'booking_due':
      return withAssignee(a.overdue ? t.booking_overdue(subject, date) : t.booking_due(subject, date), a, nameOf)
    case 'decision_due':
      return t.decision_due(subject, date)
    case 'free_cancel_due':
      return withAssignee(t.free_cancel_due(subject, date), a, nameOf)
    case 'sale_opens':
      return withAssignee(t.sale_opens(subject, date), a, nameOf)
    case 'transfer_to_confirm':
      if (a.assignee_member_id === undefined) return t.transfer_to_confirm(who)
      return t.transfer_to_confirm_for(who, (a.assignee_member_id && nameOf(a.assignee_member_id)) || t.someoneElse)
    case 'transfer_received':
      return t.transfer_received(who)
    case 'expense_changed':
      return t.expense_changed(who, subject)
    case 'held_change_set':
      return t.held_change_set
    case 'restored':
      return t.restored(who)
    case 'final_set':
      return t.final_set(who)
    case 'approval_needed':
      return a.target.type === 'member' ? t.removal_needed(who, subject) : t.deletion_needed(who)
    case 'inbox_pending':
      return copy.inbox.attention(a.count ?? 1)
    default:
      a.kind satisfies never
      return null
  }
}

/** Where a 提醒 leads. The server names the thing; the page picks the screen. */
export function attentionPath(a: Attention): string {
  const book = a.target.book_id
  switch (a.target.type) {
    case 'booking':
      return routes.bookings(book)
    case 'item':
      // decision_due's date is the deadline, not the item's day: open the item wherever it is.
      if (a.kind === 'decision_due') return routes.itemById(book, a.target.id)
      return a.date ? routes.day(book, a.date) : routes.itinerary(book)
    case 'transfer':
    case 'expense':
      return routes.ledger(book)
    case 'change_set':
      return a.kind === 'held_change_set' ? `${routes.activity(book)}#held` : routes.activity(book)
    case 'snapshot':
      return routes.history(book)
    case 'book':
    case 'member':
      return routes.settings(book)
    case 'attachment':
      return routes.inbox(book)
    default:
      a.target.type satisfies never
      return routes.today(book)
  }
}
