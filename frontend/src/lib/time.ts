import type { DateString, ItemTime, Timestamp } from '@/api/types'
import { now as clockNow } from './clock'

/**
 * Dates and times are always read in the BOOK's timezone (architecture.md §4.8),
 * never the browser's. Calendar dates (`YYYY-MM-DD`) carry no zone at all, so
 * arithmetic on them is done in UTC to stay zone-independent.
 */

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六'] as const

function parseDate(date: DateString): { y: number; m: number; d: number } {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date)
  if (!match) throw new RangeError(`not a YYYY-MM-DD date: ${date}`)
  return { y: Number(match[1]), m: Number(match[2]), d: Number(match[3]) }
}

function toUtcMs(date: DateString): number {
  const { y, m, d } = parseDate(date)
  return Date.UTC(y, m - 1, d)
}

function fromUtcMs(ms: number): DateString {
  return new Date(ms).toISOString().slice(0, 10)
}

/** Today's calendar date in `timeZone`. "Now" comes from lib/clock, so tests can pin it. */
export function todayIn(timeZone: string, now: Date = clockNow()): DateString {
  // en-CA formats as YYYY-MM-DD.
  return new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)
}

/** The wall-clock time in `timeZone`, `HH:MM` (24h). */
export function clockIn(timeZone: string, now: Date = clockNow()): string {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(now)
  const get = (t: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === t)?.value ?? '00'
  return `${get('hour')}:${get('minute')}`
}

/** Whole days from `from` to `to` (positive when `to` is later). */
export function daysBetween(from: DateString, to: DateString): number {
  return Math.round((toUtcMs(to) - toUtcMs(from)) / 86_400_000)
}

export function addDays(date: DateString, n: number): DateString {
  return fromUtcMs(toUtcMs(date) + n * 86_400_000)
}

/** Every date from start to end inclusive. */
export function dateRange(start: DateString, end: DateString): DateString[] {
  const n = daysBetween(start, end)
  return Array.from({ length: Math.max(0, n + 1) }, (_, i) => addDays(start, i))
}

/** "周三" */
export function weekday(date: DateString): string {
  return `周${WEEKDAYS[new Date(toUtcMs(date)).getUTCDay()]}`
}

/** "三" — the bare weekday for compact places like the date strip. */
export function weekdayShort(date: DateString): string {
  return WEEKDAYS[new Date(toUtcMs(date)).getUTCDay()] ?? ''
}

/** "3/4" */
export function formatMonthDay(date: DateString): string {
  const { m, d } = parseDate(date)
  return `${m}/${d}`
}

/** "3/4 周一" */
export function formatDayLabel(date: DateString): string {
  return `${formatMonthDay(date)} ${weekday(date)}`
}

/** "3/4 – 3/8" */
export function formatDateSpan(start: DateString, end: DateString): string {
  return `${formatMonthDay(start)} – ${formatMonthDay(end)}`
}

/** "09:05" → "9:05"; times are already local to the book. */
export function formatClock(time: string): string {
  return time.replace(/^0(\d):/, '$1:')
}

/** What the timeline shows in its left column. */
export function formatItemTime(time: ItemTime): { primary: string; secondary: string | null } {
  switch (time.kind) {
    case 'exact':
      return { primary: formatClock(time.start), secondary: null }
    case 'range':
      return { primary: formatClock(time.start), secondary: formatClock(time.end) }
    case 'period':
      return { primary: time.label, secondary: null }
    case 'none':
      return { primary: '', secondary: null }
  }
}

/** A UTC timestamp shown in the book's zone: "12/18 22:30". */
export function formatTimestamp(ts: Timestamp, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(new Date(ts))
  const get = (t: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === t)?.value ?? ''
  return `${get('month')}/${get('day')} ${get('hour')}:${get('minute')}`
}

/** The calendar date of a UTC timestamp in the book's zone. */
export function timestampDate(ts: Timestamp, timeZone: string): DateString {
  return todayIn(timeZone, new Date(ts))
}
