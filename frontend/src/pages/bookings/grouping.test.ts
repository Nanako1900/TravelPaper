import { describe, expect, it } from 'vitest'
import type { Booking } from '@/api/types'
import { groupBookings, groupOf } from './grouping'

const ME = 'me'

function booking(id: string, patch: Partial<Booking> = {}): Booking {
  return {
    id,
    book_id: 'b',
    version: 1,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    updated_by_member_id: 'me',
    title: id,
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

describe('groupOf', () => {
  it('puts mine and unclaimed first, others next, done or dropped last', () => {
    expect(groupOf(booking('a'), ME)).toBe('yours')
    expect(groupOf(booking('a', { assignee_member_id: ME }), ME)).toBe('yours')
    expect(groupOf(booking('a', { assignee_member_id: 'he' }), ME)).toBe('others')
    expect(groupOf(booking('a', { assignee_member_id: ME, status: 'booked' }), ME)).toBe('closed')
    expect(groupOf(booking('a', { status: 'dropped' }), ME)).toBe('closed')
  })
})

describe('groupBookings', () => {
  it('sorts by latest booking day, undated last, then title', () => {
    const list = [
      booking('无日期'),
      booking('晚', { due_date: '2027-01-10' }),
      booking('早', { due_date: '2027-01-02' }),
      booking('他的', { assignee_member_id: 'he' }),
    ]
    const g = groupBookings(list, ME)
    expect(g.yours.map((b) => b.id)).toEqual(['早', '晚', '无日期'])
    expect(g.others.map((b) => b.id)).toEqual(['他的'])
    expect(g.closed).toEqual([])
  })

  it('lists booked before dropped', () => {
    const g = groupBookings([booking('x', { status: 'dropped' }), booking('y', { status: 'booked' })], ME)
    expect(g.closed.map((b) => b.id)).toEqual(['y', 'x'])
  })

  it('keeps a pinned row in its group after it changed', () => {
    const done = booking('刚订好', { status: 'booked', assignee_member_id: ME })
    const g = groupBookings([done], ME, new Map([['刚订好', 'yours']]))
    expect(g.yours.map((b) => b.id)).toEqual(['刚订好'])
    expect(g.closed).toEqual([])
  })
})
