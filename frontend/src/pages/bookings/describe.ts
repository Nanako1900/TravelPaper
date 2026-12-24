import type { Booking, Member } from '@/api/types'
import { copy } from '@/copy'
import { formatMoney, type MoneyBook } from '@/lib/money'

const t = copy.bookings

/** "你" for me, the member's name for anyone else, null when unknown. */
export function memberName(id: string | null | undefined, me: string, members: Member[]): string | null {
  if (!id) return null
  if (id === me) return copy.common.you
  return members.find((m) => m.id === id)?.name ?? null
}

/** Who is responsible, in words. */
export function ownerLine(b: Booking, me: string, members: Member[]): string {
  const name = memberName(b.assignee_member_id, me, members)
  if (b.status === 'booked') return t.bookedBy(name ?? t.someone)
  if (b.assignee_member_id === null) return t.unclaimed
  if (b.assignee_member_id === me) return t.mine
  return t.by(name ?? t.someone)
}

/** "实付 JP¥36,000 · 确认号 A-1", or null when neither is known. */
export function paidLine(b: Booking, book: MoneyBook): string | null {
  const parts = [
    b.paid ? t.paid(formatMoney(b.paid, book)) : null,
    b.confirmation_no ? t.confirmation(b.confirmation_no) : null,
  ]
  const text = parts.filter(Boolean).join(' · ')
  return text || null
}

/** Their version, short, for the conflict notice. */
export function conflictSummary(b: Booking, book: MoneyBook, me: string, members: Member[]): string {
  return [b.title, ownerLine(b, me, members), t.status[b.status], paidLine(b, book), b.note].filter(Boolean).join(' · ')
}
