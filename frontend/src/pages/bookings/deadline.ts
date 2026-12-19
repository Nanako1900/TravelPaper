import type { Booking, DateString } from '@/api/types'
import { copy } from '@/copy'
import { daysBetween, formatMonthDay } from '@/lib/time'

const t = copy.bookings

/** Within this many days a deadline counts as close. */
export const SOON_DAYS = 3

export type Urgency = 'past' | 'today' | 'tomorrow' | 'soon' | 'later'

export function urgencyOf(date: DateString, today: DateString): { urgency: Urgency; days: number } {
  const days = daysBetween(today, date)
  if (days < 0) return { urgency: 'past', days: -days }
  if (days === 0) return { urgency: 'today', days }
  if (days === 1) return { urgency: 'tomorrow', days }
  if (days <= SOON_DAYS) return { urgency: 'soon', days }
  return { urgency: 'later', days }
}

function urgencyWords(urgency: Urgency, days: number): string | null {
  switch (urgency) {
    case 'past':
      return t.urgency.past(days)
    case 'today':
      return t.urgency.today
    case 'tomorrow':
      return t.urgency.tomorrow
    case 'soon':
      return t.urgency.soon(days)
    case 'later':
      return null
  }
}

export interface DeadlineLine {
  kind: 'due' | 'cancel'
  text: string
  /** Close or past: drawn as "要处理", and the words already say so. */
  urgent: boolean
}

function line(kind: DeadlineLine['kind'], date: DateString, today: DateString): DeadlineLine {
  const { urgency, days } = urgencyOf(date, today)
  const head = kind === 'due' ? t.due(formatMonthDay(date)) : t.freeCancel(formatMonthDay(date))
  const words = urgencyWords(urgency, days)
  return { kind, text: words ? `${head} · ${words}` : head, urgent: urgency !== 'later' }
}

/**
 * The deadlines a row shows, in words: the latest day to book (only while it
 * is still to do) and the free-cancellation deadline (unless it was dropped).
 */
export function deadlineLines(b: Booking, today: DateString): DeadlineLine[] {
  const lines: DeadlineLine[] = []
  if (b.status === 'todo' && b.due_date) lines.push(line('due', b.due_date, today))
  if (b.status !== 'dropped' && b.free_cancel_until) lines.push(line('cancel', b.free_cancel_until, today))
  return lines
}
