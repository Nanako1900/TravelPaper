import { describe, expect, it } from 'vitest'
import { request } from '@/api/client'
import type { BalanceSummary, Expense, TaxRefundOverview } from '@/api/types'
import { db } from './db'
import { SAMPLE_LEDGER } from './fixtures/sampleLedger'
import { SAMPLE } from './fixtures/sampleTrip'

const base = `/books/${SAMPLE.bookId}`
const { me, he } = SAMPLE.members
const E = SAMPLE_LEDGER.expenses
const find = (id: string) => db.expenses.find((e) => e.id === id) as Expense
const summary = async () => (await request<BalanceSummary>(`${base}/balances`)).data
const amounts = (inTransit: number, below: number, missing = 0, unknown = 0) => ({
  in_transit: { amount: inTransit, currency: 'CNY' },
  below_threshold: { amount: below, currency: 'CNY' },
  missing_rate_count: missing,
  unknown_threshold_count: unknown,
})

describe('refund_summary (openapi 0.13.0)', () => {
  it('tells apart on the way and below the threshold, mine and shared; both pages get the same', async () => {
    const s = await summary()
    // Mine: my personal coat; below: the drugstore, ¥4,200 without tax. Shared: 小禾's cup, confirmed.
    expect(s.refund_summary).toEqual({ mine: amounts(9700, 2037), shared: amounts(7275, 2037) })
    expect(s.pending_refunds.amount).toBe(9700 + 7275)
    const list = (await request<TaxRefundOverview>(`${base}/tax-refunds`)).data
    expect(list.refund_summary).toEqual(s.refund_summary)
  })

  it("never lets a personal purchase move anyone else's numbers", async () => {
    const drug = find(E.drugstore)
    // A personal purchase of mine at the same shop, day and passport brings my view over the threshold.
    db.expenses.push({ ...drug, id: 'mine-only', split: { mode: 'personal', parts: [{ member_id: me }] } })
    expect((await summary()).refund_summary).toEqual({
      mine: amounts(9700 + 2037 + 2037, 0),
      shared: amounts(7275, 2037),
    })
    const book = db.books[0]
    if (book) book.me = he
    expect((await summary()).refund_summary).toEqual({ mine: amounts(7275, 0), shared: amounts(7275, 2037) })
  })

  it('counts, without guessing, what has no rate or no threshold', async () => {
    const usd = { amount: 1000, currency: 'USD' }
    const drug = find(E.drugstore)
    const inUsd = (id: string, status: 'pending_customs' | 'customs_confirmed'): Expense => ({
      ...drug,
      id,
      amount: usd,
      payers: [{ member_id: me, amount: 1000 }],
      tax_refund: { ...drug.tax_refund!, status, tax_included: usd, estimated_refund: { amount: 90, currency: 'USD' } },
    })
    db.expenses.push(inUsd('no-rate', 'customs_confirmed'), inUsd('no-threshold', 'pending_customs'))
    expect((await summary()).refund_summary).toEqual({
      mine: amounts(9700, 2037, 1, 1),
      shared: amounts(7275, 2037, 1, 1),
    })
  })

  it('refuses a tax-included price above the expense', async () => {
    const tax_refund = { tax_included: { amount: 4621, currency: 'JPY' } }
    await expect(
      request(`${base}/expenses/${E.drugstore}`, { method: 'PATCH', ifMatch: 1, body: { tax_refund } }),
    ).rejects.toMatchObject({ code: 'rule_violation', details: { rule: 'tax_included_exceeds_amount' } })
  })
})
