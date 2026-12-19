/**
 * The 示例之旅's ledger: expenses, the agreed rate and no transfers yet. All
 * fictional — shops, amounts and receipts are invented (ui.md §9).
 *
 * Book: local JPY, settle CNY. 1 JPY = 0.0485 CNY. A few things to look at:
 *  - every split mode (equal, subset, shares, exact, personal);
 *  - a card payment with 实际扣款 (`charged`) that overrides the rate;
 *  - one expense in USD with no agreed rate: it cannot be converted;
 *  - tax refunds in each state, one below the ¥5,000 shop-day threshold
 *    (¥4,200 tax-excluded, ¥800 short — the example in product design §6.8);
 *  - 阿树's personal purchase, which nobody else sees.
 */
import type { Expense, ItemType, Money, Payer, Split, TaxRefund, Versioned } from '@/api/types'
import { addDays } from '@/lib/time'
import { uuid } from '../ids'
import { SAMPLE } from './sampleTrip'

/** A stored rate: the contract's Rate plus what every stored entity carries. */
export interface StoredRate extends Versioned {
  currency: string
  rate: string
}

/** A transfer someone marked (suggested ones are computed, never stored). */
export interface StoredTransfer extends Versioned {
  from_member_id: string
  to_member_id: string
  amount: Money
  status: 'sent' | 'confirmed'
}

export const SAMPLE_LEDGER = {
  expenses: {
    hotelA: uuid(0x801),
    museum: uuid(0x802),
    lunch: uuid(0x803),
    dinner: uuid(0x804),
    onsen: uuid(0x805),
    pottery: uuid(0x806),
    drugstore: uuid(0x807),
    coat: uuid(0x808),
    scarf: uuid(0x809),
    sim: uuid(0x80a),
    snacks: uuid(0x80b),
  },
  rateJpy: uuid(0x851),
  jpyRate: '0.0485',
} as const

const yen = (amount: number): Money => ({ amount, currency: 'JPY' })

interface Seed {
  id: string
  day: number
  description: string
  category: ItemType
  amount: Money
  payers: Payer[]
  split: Split
  charged?: Money
  item?: number
  booking?: string
  taxRefund?: Omit<TaxRefund, 'hints' | 'purchase_date'> & { purchaseDay: number }
}

function seeds(): Seed[] {
  const { me, he, tuan } = SAMPLE.members
  const e = SAMPLE_LEDGER.expenses
  const all: Split = { mode: 'equal', parts: [{ member_id: me }, { member_id: he }, { member_id: tuan }] }
  const paidBy = (member_id: string, amount: Money): Payer[] => [{ member_id, amount: amount.amount }]
  return [
    {
      id: e.hotelA,
      day: -20,
      description: '河畔旅舍 2 晚',
      category: 'stay',
      amount: yen(36000),
      payers: paidBy(he, yen(36000)),
      split: all,
      item: 2,
      booking: SAMPLE.bookings.hotelA,
    },
    {
      id: e.museum,
      day: -12,
      description: '雾川博物馆门票',
      category: 'sight',
      amount: yen(4500),
      payers: paidBy(he, yen(4500)),
      split: all,
      item: 5,
      booking: SAMPLE.bookings.museum,
    },
    {
      id: e.sim,
      day: -5,
      description: '电话卡',
      category: 'other',
      amount: yen(3000),
      charged: { amount: 15230, currency: 'CNY' },
      payers: paidBy(me, yen(3000)),
      split: all,
    },
    {
      id: e.lunch,
      day: 1,
      description: '市场午饭',
      category: 'food',
      amount: yen(3300),
      payers: paidBy(me, yen(3300)),
      split: all,
      item: 6,
    },
    {
      id: e.dinner,
      day: 0,
      description: '河边晚饭',
      category: 'food',
      amount: yen(12600),
      payers: paidBy(tuan, yen(12600)),
      split: { mode: 'subset', parts: [{ member_id: me }, { member_id: tuan }] },
      item: 4,
    },
    {
      id: e.onsen,
      day: 1,
      description: '雾川汤屋',
      category: 'other',
      amount: yen(6000),
      payers: paidBy(me, yen(6000)),
      split: {
        mode: 'exact',
        parts: [
          { member_id: me, amount: 2000 },
          { member_id: he, amount: 2500 },
          { member_id: tuan, amount: 1500 },
        ],
      },
      item: 8,
    },
    {
      id: e.pottery,
      day: 3,
      description: '星原工坊的陶杯',
      category: 'shop',
      amount: yen(16500),
      payers: paidBy(he, yen(16500)),
      split: {
        mode: 'shares',
        parts: [
          { member_id: me, shares: 2 },
          { member_id: he, shares: 1 },
        ],
      },
      item: 15,
      taxRefund: {
        status: 'customs_confirmed',
        passport_member_id: he,
        store: '星原工坊',
        purchaseDay: 3,
        tax_rate: '0.10',
        tax_included: yen(16500),
        estimated_refund: yen(1500),
        refunded: null,
        refund_method: '退到卡上',
      },
    },
    {
      id: e.drugstore,
      day: 1,
      description: '雾川药妆的小物',
      category: 'shop',
      amount: yen(4620),
      payers: paidBy(me, yen(4620)),
      split: { mode: 'subset', parts: [{ member_id: me }, { member_id: tuan }] },
      taxRefund: {
        status: 'pending_customs',
        passport_member_id: me,
        store: '雾川药妆',
        purchaseDay: 1,
        tax_rate: '0.10',
        tax_included: yen(4620),
        estimated_refund: yen(420),
        refunded: null,
        refund_method: null,
      },
    },
    {
      id: e.coat,
      day: 2,
      description: '雾川百货的外套',
      category: 'shop',
      amount: yen(22000),
      payers: paidBy(me, yen(22000)),
      split: { mode: 'personal', parts: [{ member_id: me }] },
      taxRefund: {
        status: 'pending_customs',
        passport_member_id: me,
        store: '雾川百货',
        purchaseDay: 2,
        tax_rate: '0.10',
        tax_included: yen(22000),
        estimated_refund: yen(2000),
        refunded: null,
        refund_method: '机场退税机，退到卡上',
      },
    },
    {
      id: e.scarf,
      day: 2,
      description: '雾川百货的围巾',
      category: 'shop',
      amount: yen(11000),
      payers: paidBy(he, yen(11000)),
      split: all,
      taxRefund: {
        status: 'refunded',
        passport_member_id: he,
        store: '雾川百货',
        purchaseDay: 2,
        tax_rate: '0.10',
        tax_included: yen(11000),
        estimated_refund: yen(1000),
        refunded: yen(950),
        refund_method: '退到卡上',
      },
    },
    {
      id: e.snacks,
      day: 4,
      description: '机场买的点心',
      category: 'food',
      amount: { amount: 2500, currency: 'USD' },
      payers: paidBy(he, { amount: 2500, currency: 'USD' }),
      split: all,
    },
  ]
}

export interface SampleLedger {
  expenses: Expense[]
  rates: StoredRate[]
  transfers: StoredTransfer[]
}

/** The ledger relative to the trip's first day; `today` dates nothing in the future of it. */
export function buildSampleLedger(bookId: string, startDate: string, now: Date): SampleLedger {
  const stamp = (minutesAgo: number) => new Date(now.getTime() - minutesAgo * 60_000).toISOString()
  const expenses = seeds().map((s, i): Expense => {
    const { purchaseDay, ...tr } = s.taxRefund ?? { purchaseDay: 0 }
    return {
      id: s.id,
      book_id: bookId,
      version: 1,
      created_at: stamp(4000 - i * 10),
      updated_at: stamp(4000 - i * 10),
      updated_by_member_id: s.payers[0]?.member_id ?? SAMPLE.members.me,
      date: addDays(startDate, s.day),
      description: s.description,
      category: s.category,
      amount: s.amount,
      charged: s.charged ?? null,
      payers: s.payers,
      split: s.split,
      item_id: s.item ? uuid(0x200 + s.item) : null,
      booking_id: s.booking ?? null,
      tax_refund: s.taxRefund
        ? ({ ...tr, purchase_date: addDays(startDate, purchaseDay), hints: [] } as TaxRefund)
        : null,
      effective: null,
      attachment_ids: [],
    }
  })
  const rates: StoredRate[] = [
    {
      id: SAMPLE_LEDGER.rateJpy,
      book_id: bookId,
      version: 1,
      created_at: stamp(5000),
      updated_at: stamp(5000),
      updated_by_member_id: SAMPLE.members.he,
      currency: 'JPY',
      rate: SAMPLE_LEDGER.jpyRate,
    },
  ]
  return { expenses, rates, transfers: [] }
}
