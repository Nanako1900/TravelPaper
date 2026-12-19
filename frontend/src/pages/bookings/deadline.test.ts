import { describe, expect, it } from 'vitest'
import type { Booking } from '@/api/types'
import { deadlineLines, urgencyOf } from './deadline'

const TODAY = '2027-01-10'

function booking(patch: Partial<Booking>): Booking {
  return {
    id: 'x',
    book_id: 'b',
    version: 1,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    updated_by_member_id: 'me',
    title: '山庄',
    item_id: null,
    assignee_member_id: null,
    due_date: null,
    status: 'todo',
    paid: null,
    free_cancel_until: null,
    confirmation_no: null,
    note: null,
    expense_id: null,
    ...patch,
  }
}

describe('urgencyOf', () => {
  it('classifies past, today, tomorrow, soon and later', () => {
    expect(urgencyOf('2027-01-08', TODAY)).toEqual({ urgency: 'past', days: 2 })
    expect(urgencyOf('2027-01-10', TODAY)).toEqual({ urgency: 'today', days: 0 })
    expect(urgencyOf('2027-01-11', TODAY)).toEqual({ urgency: 'tomorrow', days: 1 })
    expect(urgencyOf('2027-01-13', TODAY)).toEqual({ urgency: 'soon', days: 3 })
    expect(urgencyOf('2027-01-14', TODAY)).toEqual({ urgency: 'later', days: 4 })
  })
})

describe('deadlineLines', () => {
  it('says in words when the latest booking day is close or past', () => {
    expect(deadlineLines(booking({ due_date: '2027-01-08' }), TODAY)).toEqual([
      { kind: 'due', text: '最晚 1/8 订 · 已经过了 2 天', urgent: true },
    ])
    expect(deadlineLines(booking({ due_date: '2027-01-10' }), TODAY)[0]?.text).toBe('最晚 1/10 订 · 就是今天')
    expect(deadlineLines(booking({ due_date: '2027-01-11' }), TODAY)[0]?.text).toBe('最晚 1/11 订 · 就是明天')
    expect(deadlineLines(booking({ due_date: '2027-01-12' }), TODAY)[0]?.text).toBe('最晚 1/12 订 · 还剩 2 天')
  })

  it('adds nothing when the deadline is far away', () => {
    expect(deadlineLines(booking({ due_date: '2027-02-01' }), TODAY)).toEqual([
      { kind: 'due', text: '最晚 2/1 订', urgent: false },
    ])
  })

  it('shows the free-cancellation deadline for booked rows, not the booking day', () => {
    const b = booking({ status: 'booked', due_date: '2027-01-01', free_cancel_until: '2027-01-12' })
    expect(deadlineLines(b, TODAY)).toEqual([{ kind: 'cancel', text: '1/12 前可以免费取消 · 还剩 2 天', urgent: true }])
  })

  it('shows no deadlines for a dropped booking', () => {
    expect(
      deadlineLines(booking({ status: 'dropped', due_date: '2027-01-01', free_cancel_until: '2027-01-02' }), TODAY),
    ).toEqual([])
  })
})
