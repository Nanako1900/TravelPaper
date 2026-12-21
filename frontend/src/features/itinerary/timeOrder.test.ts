import { describe, expect, it } from 'vitest'
import type { ItemTime } from '@/api/types'
import { periodEndHour, periodReference, periodsOutOfOrder, timeOrderKey } from './timeOrder'

const at = (id: string, time: ItemTime) => ({ id, time })
const exact = (start: string): ItemTime => ({ kind: 'exact', start })
const period = (label: string): ItemTime => ({ kind: 'period', label })

describe('periodsOutOfOrder', () => {
  it('marks 中午 listed after the 18:00 dinner, with the time it really comes before', () => {
    const items = [at('a', period('上午')), at('b', exact('14:30')), at('c', exact('18:00')), at('d', period('中午'))]
    expect([...periodsOutOfOrder(items)]).toEqual([['d', '18:00']])
  })

  it('leaves periods that still fit where they are, and labels it cannot place', () => {
    const items = [
      at('a', exact('12:30')),
      at('b', period('下午')),
      at('c', exact('19:30')),
      at('d', period('晚上')),
      at('e', period('随时')),
      at('f', { kind: 'none' }),
    ]
    expect(periodsOutOfOrder(items).size).toBe(0)
  })

  it('knows the usual period words', () => {
    expect(periodEndHour('上午')).toBe(12)
    expect(periodEndHour('中午')).toBe(14)
    expect(periodEndHour('下午茶')).toBe(18)
    expect(periodEndHour('雨天')).toBeNull()
  })
})

describe('timeOrderKey (openapi ItemTime 0.10.0)', () => {
  const key = (time: ItemTime) => timeOrderKey(time)
  it('puts known periods at their reference time, among clock times', () => {
    expect(periodReference(' 中午 ')).toBe('12:00')
    expect(periodReference('Lunch')).toBe('12:00')
    expect(periodReference('下午茶')).toBe('15:00')
    expect(periodReference('午饭后')).toBeNull()
    expect(key({ kind: 'exact', start: '11:30' }) < key({ kind: 'period', label: '中午' })).toBe(true)
    expect(key({ kind: 'period', label: '中午' }) < key({ kind: 'range', start: '12:30', end: '13:00' })).toBe(true)
  })

  it('puts custom periods after every time, and no time last', () => {
    const custom = key({ kind: 'period', label: '午饭后' })
    expect(key({ kind: 'exact', start: '23:59' }) < custom).toBe(true)
    expect(key({ kind: 'period', label: '深夜' }) < custom).toBe(true)
    expect(custom < key({ kind: 'none' })).toBe(true)
  })
})
