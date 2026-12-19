import { describe, expect, it } from 'vitest'
import type { DaySummary } from '@/api/types'
import { myTurn } from './myTurn'
import { routeSegments } from './routeSegments'
import type { Booking } from '@/api/types'

const day = (date: string, city: string | null, stay: string | null = null): DaySummary => ({
  date,
  version: 0,
  updated_by_member_id: null,
  city,
  title: null,
  item_count: 0,
  stay_item_id: null,
  stay_title: stay,
  drift: 0,
  photo_id: null,
})

describe('routeSegments', () => {
  it('groups consecutive days by city and counts nights up to the move', () => {
    const days = [
      day('2030-03-01', 'A', '旅舍'),
      day('2030-03-02', 'A'),
      day('2030-03-03', 'B', '山庄'),
      day('2030-03-04', 'B'),
      day('2030-03-05', 'B'),
    ]
    expect(routeSegments(days, '2030-03-05')).toEqual([
      { city: 'A', from: '2030-03-01', to: '2030-03-03', nights: 2, stayTitle: '旅舍' },
      { city: 'B', from: '2030-03-03', to: '2030-03-05', nights: 2, stayTitle: '山庄' },
    ])
  })

  it('treats a day with no city as its own segment', () => {
    expect(routeSegments([day('2030-03-01', null), day('2030-03-02', null)], '2030-03-02')).toHaveLength(1)
  })
})

const booking = (id: string, assignee: string | null, status: Booking['status'], due: string | null): Booking => ({
  id,
  book_id: 'b',
  version: 1,
  created_at: '',
  updated_at: '',
  updated_by_member_id: 'me',
  title: id,
  item_id: null,
  assignee_member_id: assignee,
  due_date: due,
  status,
  paid: null,
  free_cancel_until: null,
  confirmation_no: null,
  note: null,
  expense_id: null,
})

describe('myTurn', () => {
  const list = [
    booking('mine', 'me', 'todo', '2030-03-05'),
    booking('nobody', null, 'todo', '2030-03-01'),
    booking('other', 'x', 'todo', '2030-03-01'),
    booking('done', 'me', 'booked', null),
    booking('undated', null, 'todo', null),
  ]

  it('keeps to-dos that are mine or unclaimed, by due date', () => {
    expect(myTurn(list, 'me').map((b) => b.id)).toEqual(['nobody', 'mine', 'undated'])
  })

  it('keeps rows the user just acted on', () => {
    expect(myTurn(list, 'me', new Set(['done', 'other'])).map((b) => b.id)).toEqual([
      'nobody',
      'other',
      'mine',
      'done',
      'undated',
    ])
  })
})
