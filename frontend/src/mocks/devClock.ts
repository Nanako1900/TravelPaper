import { setNow } from '@/lib/clock'
import { addDays } from '@/lib/time'
import { db } from './db'
import { TIMEZONE } from './fixtures/sampleTrip'

/**
 * Look at the 示例之旅 on a given day of the trip in `npm run dev`:
 *   localStorage.setItem('tp:mock-trip-day', '1 16:00')  // day 2 of the trip, 16:00 there
 *   localStorage.setItem('tp:mock-trip-day', '-1')       // the day before departure
 *   localStorage.setItem('tp:mock-trip-day', '5')        // the day after a 5-day trip
 * Remove the key to go back to the real date.
 */
export const TRIP_DAY_STORAGE_KEY = 'tp:mock-trip-day'

export function applyDevTripDay(raw: string | null): void {
  const match = raw ? /^(-?\d+)(?:\s+(\d{2}:\d{2}))?$/.exec(raw.trim()) : null
  const start = db.books[0]?.start_date
  if (!match || !start || TIMEZONE !== 'Asia/Tokyo') return
  const date = addDays(start, Number(match[1]))
  setNow(new Date(`${date}T${match[2] ?? '10:00'}:00+09:00`))
}
