import { describe, expect, it } from 'vitest'
import type { Attention } from '@/api/types'
import { attentionPath, attentionText } from './attention'

const base: Attention = {
  kind: 'booking_due',
  target: { book_id: 'b1', type: 'booking', id: 'k1' },
  subject: '雾川到星原的特急',
  date: '2030-03-01',
  actor_member_id: null,
}
const names = (id: string) => ({ he: '小禾', me: '你' })[id] ?? null

describe('attentionText', () => {
  it('phrases each kind from its data', () => {
    expect(attentionText(base, names)).toBe('「雾川到星原的特急」最晚 3/1 要订')
    expect(attentionText({ ...base, kind: 'free_cancel_due' }, names)).toBe('「雾川到星原的特急」3/1 前可以免费取消')
    expect(attentionText({ ...base, kind: 'sale_opens', date: null }, names)).toBe('「雾川到星原的特急」快开售了')
    expect(attentionText({ ...base, kind: 'expense_changed', actor_member_id: 'he' }, names)).toBe(
      '小禾改了一笔账「雾川到星原的特急」',
    )
    expect(attentionText({ ...base, kind: 'final_set', actor_member_id: 'gone' }, names)).toBe('有人定了稿')
    expect(attentionText({ ...base, kind: 'held_change_set' }, names)).toBe('你的 AI 有改动等你确认')
    expect(
      attentionText(
        { ...base, kind: 'approval_needed', target: { book_id: 'b1', type: 'book', id: 'b1' }, actor_member_id: 'he' },
        names,
      ),
    ).toBe('小禾想删除这本书，等你同意')
    expect(
      attentionText(
        {
          ...base,
          kind: 'approval_needed',
          target: { book_id: 'b1', type: 'member', id: 'm3' },
          subject: '团团',
          actor_member_id: 'he',
        },
        names,
      ),
    ).toBe('小禾想把团团移出这本书，等你同意')
  })
})

describe('attentionPath', () => {
  it('picks the page from the target type', () => {
    expect(attentionPath(base)).toBe('/b/b1/bookings')
    expect(attentionPath({ ...base, target: { book_id: 'b1', type: 'item', id: 'i' } })).toBe('/b/b1/days/2030-03-01')
    expect(attentionPath({ ...base, target: { book_id: 'b1', type: 'change_set', id: 'c' } })).toBe('/b/b1/activity')
    expect(attentionPath({ ...base, target: { book_id: 'b1', type: 'transfer', id: 't' } })).toBe('/b/b1/ledger')
    expect(attentionPath({ ...base, target: { book_id: 'b1', type: 'member', id: 'm' } })).toBe('/b/b1/settings')
  })
})
