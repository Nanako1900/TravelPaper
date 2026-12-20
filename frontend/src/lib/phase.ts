import type { Book, BookPhase, DateString } from '@/api/types'
import { daysBetween, todayIn } from './time'

/**
 * Which of the three phases (product design §2) `today` falls in: 出发前
 * before the first day, 路上 from the first to the last day inclusive, 回来后
 * after it. The server computes `Book.phase` the same way; pages that also
 * show "today" use this with the same clock so the two never disagree.
 */
export function phaseOn(book: Pick<Book, 'start_date' | 'end_date'>, today: DateString): BookPhase {
  if (daysBetween(today, book.start_date) > 0) return 'before'
  if (daysBetween(book.end_date, today) > 0) return 'after'
  return 'during'
}

/** Today at the destination and the phase it puts the book in. */
export function bookToday(book: Pick<Book, 'start_date' | 'end_date' | 'timezone'>): {
  today: DateString
  phase: BookPhase
} {
  const today = todayIn(book.timezone)
  return { today, phase: phaseOn(book, today) }
}
