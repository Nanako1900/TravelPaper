import { describe, expect, it } from 'vitest'
import { nameProblem, pointCount, trimName } from './names'

// The cases of backend TestB6MemberInputsTrimBeforeLengthAndRejectControls and the openapi NameInput rule.
describe('member names (openapi NameInput)', () => {
  it.each([
    ['阿树', '阿树'],
    ['  小禾  ', '小禾'],
    ['\u3000团团\u00a0', '团团'],
    ['小禾❤️', '小禾❤️'],
    ['👨‍👩‍👧 一家', '👨‍👩‍👧 一家'],
    // 20 code points, one of them an emoji that is two UTF-16 units.
    ['一二三四五六七八九十一二三四五六七八九🍡', '一二三四五六七八九十一二三四五六七八九🍡'],
    // 20 code points plus padding: padding does not count.
    [`  ${'雾'.repeat(20)}  `, '雾'.repeat(20)],
    // JS trim would take U+FEFF; the server keeps it, so it counts.
    ['阿树\ufeff', '阿树\ufeff'],
  ])('takes %j as %j', (raw, kept) => {
    expect(nameProblem(raw)).toBeNull()
    expect(trimName(raw)).toBe(kept)
  })

  it.each([
    ['', 'required'],
    ['   ', 'required'],
    ['\u2003\u3000', 'required'],
    ['雾'.repeat(21), 'tooLong'],
    ['一二三四五六七八九十一二三四五六七八九十🍡', 'tooLong'],
    ['阿\t树', 'invalid'],
    ['阿树\n', 'invalid'],
    ['\r阿树', 'invalid'],
    ['阿\u200b树', 'invalid'],
    ['阿\u2028树', 'invalid'],
    ['阿\u2029树', 'invalid'],
    ['\u202e树阿', 'invalid'],
    ['阿\u2066树\u2069', 'invalid'],
    ['阿\u200e树', 'invalid'],
    ['阿\u061c树', 'invalid'],
    ['阿\u0085树', 'invalid'],
    ['阿\u007f树', 'invalid'],
    ['阿\ud800树', 'invalid'],
  ])('refuses %j (%s)', (raw, problem) => {
    expect(nameProblem(raw)).toBe(problem)
  })

  it('counts code points, not UTF-16 units', () => {
    expect(pointCount('🍡🍡')).toBe(2)
    expect('🍡🍡'.length).toBe(4)
  })
})
