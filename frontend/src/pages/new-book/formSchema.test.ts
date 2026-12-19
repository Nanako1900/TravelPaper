import { describe, expect, it } from 'vitest'
import { defaultValues, duplicateIndexes, newBookSchema, toCreateBookInput } from './formSchema'

const valid = { ...defaultValues, title: ' 示例之旅 ', start_date: '2027-03-04', end_date: '2027-03-08' }

describe('newBookSchema', () => {
  it('accepts a minimal book and trims the title', () => {
    const r = newBookSchema.safeParse(valid)
    expect(r.success).toBe(true)
    expect(r.data && toCreateBookInput(r.data)).toEqual({
      title: '示例之旅',
      start_date: '2027-03-04',
      end_date: '2027-03-08',
      timezone: 'Asia/Tokyo',
      local_currency: 'JPY',
      settle_currency: 'JPY',
      member_names: [],
    })
  })

  it('allows a one-day trip', () => {
    expect(newBookSchema.safeParse({ ...valid, end_date: valid.start_date }).success).toBe(true)
  })

  it('rejects an end date before the start', () => {
    const r = newBookSchema.safeParse({ ...valid, end_date: '2027-03-03' })
    expect(r.error?.issues.map((i) => [i.path.join('.'), i.message])).toEqual([
      ['end_date', '回来那天不能早于出发那天'],
    ])
  })

  it('rejects empty, too long and repeated companion names', () => {
    const r = newBookSchema.safeParse({
      ...valid,
      companions: [{ name: '小禾' }, { name: ' ' }, { name: '一二三四五六七八九十一二三四五六七八九十一' }],
    })
    expect(r.error?.issues.map((i) => i.path.join('.'))).toEqual(['companions.1.name', 'companions.2.name'])

    const dup = newBookSchema.safeParse({ ...valid, companions: [{ name: '小禾' }, { name: '小禾 ' }] })
    expect(dup.error?.issues.map((i) => [i.path.join('.'), i.message])).toEqual([
      ['companions.1.name', '这个名字已经写过了'],
    ])
  })

  it('sends companion names trimmed', () => {
    const r = newBookSchema.parse({ ...valid, companions: [{ name: ' 小禾' }, { name: '团团 ' }] })
    expect(toCreateBookInput(r).member_names).toEqual(['小禾', '团团'])
  })
})

describe('duplicateIndexes', () => {
  it('marks every repeat after the first and ignores blanks', () => {
    expect(duplicateIndexes(['a', '', 'b', 'a', ' a', ''])).toEqual([3, 4])
  })
})
