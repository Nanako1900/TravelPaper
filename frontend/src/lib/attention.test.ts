import { describe, expect, it } from 'vitest'
import type { Attention } from '@/api/types'
import { attentionPath, attentionText, mergeAttention } from './attention'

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
    expect(attentionText({ ...base, kind: 'transfer_received', actor_member_id: 'he' }, names)).toBe(
      '小禾确认收到了你转的钱',
    )
  })

  it('says a booking is overdue only when the server says so', () => {
    expect(attentionText({ ...base, overdue: true }, names)).toBe('「雾川到星原的特急」3/1 前要订，已经过期了')
    expect(attentionText({ ...base, overdue: false }, names)).toBe('「雾川到星原的特急」最晚 3/1 要订')
  })

  it('says who a reminder sent to everyone was meant for, or that nobody has it', () => {
    const to = (assignee_member_id: string | null, patch: Partial<Attention> = {}) =>
      attentionText({ ...base, assignee_member_id, ...patch }, names)
    expect(to('he')).toBe('「雾川到星原的特急」最晚 3/1 要订，原来指给小禾，现在没人接手')
    expect(to('gone')).toBe('「雾川到星原的特急」最晚 3/1 要订，原来指给别人，现在没人接手')
    expect(to(null, { overdue: true })).toBe('「雾川到星原的特急」3/1 前要订，已经过期了，还没人认领')
    expect(to(null, { kind: 'free_cancel_due' })).toBe('「雾川到星原的特急」3/1 前可以免费取消，还没人认领')
    expect(to('he', { kind: 'sale_opens' })).toBe('「雾川到星原的特急」3/1 开售，原来指给小禾，现在没人接手')
    expect(to('he', { kind: 'transfer_to_confirm', actor_member_id: 'me' })).toBe(
      '你标了一笔转给小禾的已转，对方现在确认不了，等同行人替TA确认',
    )
  })

  it('has no words for a kind it does not know, and still a page', () => {
    const later = { ...base, kind: 'something_new', target: { book_id: 'b1', type: 'something', id: 'x' } } as never
    expect(attentionText(later, names)).toBeNull()
    expect(attentionPath(later)).toBe('/b/b1')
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

describe('mergeAttention', () => {
  it('folds the files waiting in 待整理 into one line per book, where the first one was', () => {
    const file = (book: string, id: string): Attention => ({
      kind: 'inbox_pending',
      target: { book_id: book, type: 'attachment', id },
      subject: null,
      date: null,
      actor_member_id: null,
    })
    const lines = mergeAttention([base, file('b1', 'a1'), file('b2', 'a9'), file('b1', 'a2'), file('b1', 'a3')])
    expect(lines.map((l) => [l.kind, l.target.book_id, l.count])).toEqual([
      ['booking_due', 'b1', undefined],
      ['inbox_pending', 'b1', 3],
      ['inbox_pending', 'b2', 1],
    ])
    expect(attentionText(lines[1] as Attention, names)).toBe('待整理里有 3 个文件等你归档')
    expect(attentionPath(lines[1] as Attention)).toBe('/b/b1/inbox')
  })

  it("keeps the server's count of one line per book (openapi 0.7.0), and adds up any repeats", () => {
    const line = (book: string, count: number): Attention => ({
      kind: 'inbox_pending',
      count,
      target: { book_id: book, type: 'attachment', id: `${book}-newest` },
      subject: null,
      date: null,
      actor_member_id: null,
    })
    const lines = mergeAttention([line('b1', 4), line('b2', 1), line('b1', 2)])
    expect(lines.map((l) => [l.target.book_id, l.count])).toEqual([
      ['b1', 6],
      ['b2', 1],
    ])
    expect(attentionText(mergeAttention([line('b1', 4)])[0] as Attention, names)).toBe('待整理里有 4 个文件等你归档')
  })
})
