import { describe, expect, it } from 'vitest'
import { sameValue } from './equal'

describe('sameValue', () => {
  it('ignores object key order', () => {
    expect(sameValue({ from: '雾川', to: '星原' }, { to: '星原', from: '雾川' })).toBe(true)
    expect(sameValue({ a: { x: 1, y: [1, 2] } }, { a: { y: [1, 2], x: 1 } })).toBe(true)
  })

  it('sees real differences', () => {
    expect(sameValue({ a: 1 }, { a: 2 })).toBe(false)
    expect(sameValue([1, 2], [2, 1])).toBe(false)
    expect(sameValue({ a: null }, { a: 0 })).toBe(false)
    expect(sameValue([], {})).toBe(false)
  })

  it('treats a missing key like undefined', () => {
    expect(sameValue({ a: 1, b: undefined }, { a: 1 })).toBe(true)
  })
})
