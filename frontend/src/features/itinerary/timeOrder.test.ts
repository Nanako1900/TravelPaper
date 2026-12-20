import { describe, expect, it } from 'vitest'
import type { ItemTime } from '@/api/types'
import { periodEndHour, periodsOutOfOrder } from './timeOrder'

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
