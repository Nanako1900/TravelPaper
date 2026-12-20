import { describe, expect, it } from 'vitest'
import { request } from '@/api/client'
import type { ChangeSet, Expense, ListResponse, RateTable, Settlement } from '@/api/types'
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

  it('keeps the charge of a refund that arrived without a rate, and never says 已结清 until it is counted', async () => {
    const { me, he } = SAMPLE.members
    const shared = db.expenses.find((e) => e.split.mode !== 'personal')
    if (!shared) throw new Error('fixture has no shared expense')
    const krw = (amount: number) => ({ amount, currency: 'KRW' })
    db.expenses = [
      {
        ...shared,
        amount: krw(11000),
        charged: { amount: 9000, currency: 'CNY' },
        payers: [
          { member_id: me, amount: 5500 },
          { member_id: he, amount: 5500 },
        ],
        split: { mode: 'equal', parts: [{ member_id: me }, { member_id: he }] },
        tax_refund: {
          status: 'refunded',
          passport_member_id: me,
          store: '星原工坊',
          purchase_date: '2026-12-30',
          tax_rate: '0.10',
          tax_included: krw(11000),
          estimated_refund: krw(1000),
          refunded: krw(1000),
          refund_method: null,
          hints: [],
        },
      },
    ]
    db.transfers = []
    const one = await request<Expense>(`${base}/expenses/${shared.id}`)
    expect(one.data.effective).toEqual({ amount: 9000, currency: 'CNY' })
    expect((await request<Settlement>(`${base}/settlement`)).data.settled).toBe(false)
    expect((await request<RateTable>(`${base}/rates`)).data.missing).toContain('KRW')

    await request(`${base}/rates/KRW`, { method: 'PUT', body: { rate: '0.005' } })
    expect((await request<Expense>(`${base}/expenses/${shared.id}`)).data.effective).toEqual({
      amount: 8500,
      currency: 'CNY',
    })
    expect((await request<Settlement>(`${base}/settlement`)).data.settled).toBe(true)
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
