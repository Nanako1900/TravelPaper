import type { DaySummary } from '@/api/types'
import { daysBetween } from '@/lib/time'

export interface RouteSegment {
  city: string | null
  /** first day in this city */
  from: string
  /** the day you leave (next city's first day), or the trip's last day */
  to: string
  nights: number
  stayTitle: string | null
}

/**
 * Groups consecutive days by city: "雾川 d1–d3, 2 晚 · 河畔旅舍".
 * Nights end on the day you move on; the last segment ends on the last day.
 */
export function routeSegments(days: DaySummary[], endDate: string): RouteSegment[] {
  const segments: RouteSegment[] = []
  for (const day of days) {
    const last = segments[segments.length - 1]
    if (last && last.city === day.city) {
      last.stayTitle ??= day.stay_title
      continue
    }
    if (last) {
      last.to = day.date
      last.nights = daysBetween(last.from, day.date)
    }
    segments.push({
      city: day.city,
      from: day.date,
      to: endDate,
      nights: daysBetween(day.date, endDate),
      stayTitle: day.stay_title,
    })
  }
  return segments
}
