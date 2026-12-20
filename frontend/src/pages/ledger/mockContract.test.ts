import { describe, expect, it } from 'vitest'
import { request } from '@/api/client'
import type { ChangeSet, Expense, ListResponse } from '@/api/types'
import { db } from '@/mocks/db'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

const base = `/books/${SAMPLE.bookId}`
const viewAs = (id: string) => {
  const book = db.books[0]
  if (book) book.me = id
}

describe('mock ledger API follows the contract', () => {
  it('hides personal expenses from everyone but their payer: list, by id, and the activity feed', async () => {
    const mine = await request<Expense>(`${base}/expenses`, {
      method: 'POST',
      body: { amount: { amount: 900, currency: 'JPY' }, description: '自己的', split: { mode: 'personal', parts: [] } },
    })
    viewAs(SAMPLE.members.he)
    const list = await request<ListResponse<Expense>>(`${base}/expenses`)
    expect(list.data.items.map((e) => e.id)).not.toContain(mine.data.id)
    expect(list.data.items.map((e) => e.id)).not.toContain(SAMPLE_LEDGER.expenses.coat)
    await expect(request(`${base}/expenses/${mine.data.id}`)).rejects.toMatchObject({ code: 'not_found' })
    const feed = await request<ListResponse<ChangeSet>>(`${base}/changes`)
    expect(JSON.stringify(feed.data)).not.toContain('自己的')
  })

  it('creates with only an amount, using the defaults', async () => {
    const res = await request<Expense>(`${base}/expenses`, {
      method: 'POST',
      body: { amount: { amount: 1000, currency: 'JPY' } },
    })
    expect(res.status).toBe(201)
    expect(res.changeSetId).toBeTruthy()
    expect(res.data).toMatchObject({
      payers: [{ member_id: SAMPLE.members.me, amount: 1000 }],
      split: { mode: 'equal' },
      effective: { amount: 4850, currency: 'CNY' },
    })
  })

  it('refuses exact amounts that do not add up, and payers that do not add up', async () => {
    await expect(
      request(`${base}/expenses`, {
        method: 'POST',
        body: {
          amount: { amount: 1000, currency: 'JPY' },
          split: { mode: 'exact', parts: [{ member_id: SAMPLE.members.me, amount: 900 }] },
        },
      }),
    ).rejects.toMatchObject({ code: 'rule_violation', details: { rule: 'split_total' } })
    await expect(
      request(`${base}/expenses`, {
        method: 'POST',
        body: { amount: { amount: 1000, currency: 'JPY' }, payers: [{ member_id: SAMPLE.members.me, amount: 10 }] },
      }),
    ).rejects.toMatchObject({ code: 'rule_violation', details: { rule: 'payers_total' } })
  })

  it('needs If-Match to change an expense, and answers a stale one with the current version', async () => {
    const id = SAMPLE_LEDGER.expenses.lunch
    await expect(
      request(`${base}/expenses/${id}`, { method: 'PATCH', ifMatch: 9, body: { description: 'x' } }),
    ).rejects.toMatchObject({ code: 'version_conflict', details: { current: { id, version: 1 } } })
  })

  it('records an expense when a booking is marked booked with record_expense', async () => {
    const res = await request<{ expense_id: string }>(`${base}/bookings/${SAMPLE.bookings.hotelB}/mark-booked`, {
      method: 'POST',
      ifMatch: 1,
      body: { paid: { amount: 45000, currency: 'JPY' }, record_expense: true },
    })
    const e = db.expenses.find((x) => x.id === res.data.expense_id)
    expect(e).toMatchObject({ booking_id: SAMPLE.bookings.hotelB, description: '星原山庄 2 晚', category: 'stay' })
    await expect(
      request(`${base}/bookings/${SAMPLE.bookings.sim}/mark-booked`, {
        method: 'POST',
        ifMatch: 1,
        body: { record_expense: true },
      }),
    ).rejects.toMatchObject({ code: 'rule_violation', details: { rule: 'booking_payment_required' } })
  })
})
