import { describe, expect, it } from 'vitest'
import {
  addDays,
  dateRange,
  daysBetween,
  formatClock,
  formatDayLabel,
  formatItemTime,
  formatTimestamp,
  timestampDate,
  todayIn,
  weekday,
} from './time'

describe('todayIn', () => {
  it("uses the book's timezone, not the browser's", () => {
    // 2030-03-01 16:30 UTC is already 03-02 in Tokyo but still 03-01 in Los Angeles.
    const now = new Date('2030-03-01T16:30:00Z')
    expect(todayIn('Asia/Tokyo', now)).toBe('2030-03-02')
    expect(todayIn('America/Los_Angeles', now)).toBe('2030-03-01')
    expect(todayIn('UTC', now)).toBe('2030-03-01')
  })
})

describe('calendar arithmetic', () => {
  it('counts whole days across months and DST-free', () => {
    expect(daysBetween('2030-02-27', '2030-03-02')).toBe(3)
    expect(daysBetween('2030-03-02', '2030-02-27')).toBe(-3)
    expect(addDays('2030-12-30', 3)).toBe('2031-01-02')
    expect(dateRange('2030-03-30', '2030-04-01')).toEqual(['2030-03-30', '2030-03-31', '2030-04-01'])
  })

  it('rejects malformed dates', () => {
    expect(() => daysBetween('2030-3-1', '2030-03-02')).toThrow(RangeError)
  })
})

describe('labels', () => {
  it('formats weekday and day labels', () => {
    expect(weekday('2030-03-04')).toBe('周一')
    expect(formatDayLabel('2030-03-04')).toBe('3/4 周一')
  })

  it('drops the leading zero of the hour', () => {
    expect(formatClock('09:05')).toBe('9:05')
    expect(formatClock('20:20')).toBe('20:20')
  })

  it('formats each item time kind', () => {
    expect(formatItemTime({ kind: 'exact', start: '07:30' })).toEqual({ primary: '7:30', secondary: null })
    expect(formatItemTime({ kind: 'range', start: '10:30', end: '16:30' })).toEqual({
      primary: '10:30',
      secondary: '16:30',
    })
    expect(formatItemTime({ kind: 'period', label: '上午' })).toEqual({ primary: '上午', secondary: null })
    expect(formatItemTime({ kind: 'none' })).toEqual({ primary: '', secondary: null })
  })
})

describe('timestamps', () => {
  it("shows UTC timestamps in the book's zone", () => {
    expect(formatTimestamp('2030-03-01T13:30:00Z', 'Asia/Tokyo')).toBe('3/1 22:30')
    expect(formatTimestamp('2030-03-01T16:05:00Z', 'Asia/Tokyo')).toBe('3/2 01:05')
    expect(timestampDate('2030-03-01T16:05:00Z', 'Asia/Tokyo')).toBe('2030-03-02')
  })
})
