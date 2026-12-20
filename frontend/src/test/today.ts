import { setNow } from '@/lib/clock'
import { TIMEZONE } from '@/mocks/fixtures/sampleTrip'

/** UTC offset of the 示例之旅's zone (Asia/Tokyo has no daylight saving). */
const OFFSET = TIMEZONE === 'Asia/Tokyo' ? '+09:00' : 'Z'

/**
 * Pin "now" to `time` on `date` at the destination, for the app and the mock
 * backend alike. Call it after the db is seeded (the fixture's dates are
 * relative to the real today). The clock goes back to real time after each test.
 */
export function setToday(date: string, time = '10:00'): void {
  setNow(new Date(`${date}T${time}:00${OFFSET}`))
}
