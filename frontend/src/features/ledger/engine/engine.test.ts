import { describe, expect, it } from 'vitest'
import type { Expense, Money, SplitMode, TaxRefund } from '@/api/types'
import {
  allocate,
  convert,
  effectiveOf,
  fullyPriced,
  estimateRefund,
  memberBalances,
  rateMap,
  suggestTransfers,
  taxExcluded,
  type LedgerExpense,
  type LedgerInput,
  type LedgerMember,
} from '.'

/** A small seeded generator, so every "random" case is the same on every run. */
function rng(seed: number) {
  let s = seed >>> 0
  const next = () => {
    s = (s * 1664525 + 1013904223) >>> 0
    return s / 2 ** 32
  }
  return { int: (lo: number, hi: number) => lo + Math.floor(next() * (hi - lo + 1)), next }
}

const members: LedgerMember[] = [
  { id: 'a', order: 1, status: 'active' },
  { id: 'b', order: 2, status: 'active' },
  { id: 'c', order: 3, status: 'active' },
  { id: 'd', order: 4, status: 'active' },
]
const ids = members.map((m) => m.id)
const rates = rateMap([
  { currency: 'JPY', rate: '0.0485' },
  { currency: 'USD', rate: '7.1234' },
])
const yen = (amount: number): Money => ({ amount, currency: 'JPY' })
const sum = (xs: number[]) => xs.reduce((a, b) => a + b, 0)

function randomExpense(r: ReturnType<typeof rng>): LedgerExpense {
  const currency = ['JPY', 'CNY', 'USD'][r.int(0, 2)] ?? 'JPY'
  const amount = r.int(1, 500_000)
  const modes: SplitMode[] = ['equal', 'subset', 'shares', 'exact', 'personal']
  const mode = modes[r.int(0, 4)] ?? 'equal'
  const payerA = ids[r.int(0, 3)] ?? 'a'
  const twoPayers = r.int(0, 3) === 0 && mode !== 'personal'
  const first = twoPayers ? r.int(1, amount) : amount
  const payers = [{ member_id: payerA, amount: first }]
  if (twoPayers && amount - first > 0) payers.push({ member_id: payerA === 'a' ? 'b' : 'a', amount: amount - first })
  const subset = ids.filter(() => r.int(0, 1) === 1)
  const who = subset.length > 0 ? subset : ['c']
  let parts: Expense['split']['parts'] = []
  if (mode === 'equal') parts = ids.map((member_id) => ({ member_id }))
  if (mode === 'subset') parts = who.map((member_id) => ({ member_id }))
  if (mode === 'shares') parts = who.map((member_id) => ({ member_id, shares: r.int(1, 4) }))
  if (mode === 'exact') {
    const cuts = allocate(
      amount,
      who.map(() => r.int(1, 9)),
    )
    parts = who.map((member_id, i) => ({ member_id, amount: cuts[i] ?? 0 }))
  }
  if (mode === 'personal') parts = [{ member_id: payerA }]
  const charged = currency !== 'CNY' && r.int(0, 4) === 0 ? { amount: r.int(1, 100_000), currency: 'CNY' } : null
  return { amount: { amount, currency }, charged, payers, split: { mode, parts }, tax_refund: null }
}

const input = (expenses: LedgerExpense[], transfers: LedgerInput['transfers'] = []): LedgerInput => ({
  expenses,
  members,
  settle: 'CNY',
  rates,
  transfers,
})

describe('allocate', () => {
  it('parts always add up to the total, and the same input gives the same parts', () => {
    const r = rng(7)
    for (let i = 0; i < 500; i++) {
      const total = r.int(-1_000_000, 1_000_000)
      const weights = Array.from({ length: r.int(1, 6) }, () => r.int(0, 9))
      if (sum(weights) === 0) weights[0] = 1
      const parts = allocate(total, weights)
      expect(sum(parts)).toBe(total)
      expect(allocate(total, weights)).toEqual(parts)
      parts.forEach((p, k) => (weights[k] === 0 ? expect(p).toBe(0) : undefined))
    }
  })

  it('gives the leftover units one by one in join order', () => {
    expect(allocate(100, [1, 1, 1])).toEqual([34, 33, 33])
    expect(allocate(101, [1, 1, 1])).toEqual([34, 34, 33])
    expect(allocate(4, [2, 1, 1])).toEqual([2, 1, 1])
    expect(allocate(5, [2, 1, 1])).toEqual([3, 1, 1])
    expect(allocate(-100, [1, 1, 1])).toEqual([-34, -33, -33])
  })
})

describe('convert', () => {
  it('multiplies by the agreed rate and rounds half away from zero to the settle minor unit', () => {
    // 13,200 JPY × 0.0485 = 640.20 CNY → 64020 fen.
    expect(convert(yen(13200), 'CNY', rates)).toEqual({ amount: 64020, currency: 'CNY' })
    // 1 JPY × 0.0485 = 0.0485 CNY → 0.05 (4.85 fen rounds to 5).
    expect(convert(yen(1), 'CNY', rates)).toEqual({ amount: 5, currency: 'CNY' })
    // $25.00 × 7.1234 = 178.085 → 178.09
    expect(convert({ amount: 2500, currency: 'USD' }, 'CNY', rates)).toEqual({ amount: 17809, currency: 'CNY' })
  })

  it('cannot convert without a rate, and never guesses', () => {
    expect(convert({ amount: 100, currency: 'EUR' }, 'CNY', rates)).toBeNull()
  })
})

describe('balances and settlement', () => {
  it('nets add up to zero, and executing every suggested transfer settles everyone', () => {
    const r = rng(42)
    for (let round = 0; round < 200; round++) {
      const expenses = Array.from({ length: r.int(1, 12) }, () => randomExpense(r))
      const balances = memberBalances(input(expenses))
      expect(sum(balances.map((b) => b.net))).toBe(0)
      expect(memberBalances(input(expenses))).toEqual(balances)

      const nets = balances.map((b, i) => ({ member_id: b.member_id, net: b.net, order: i + 1 }))
      const transfers = suggestTransfers(nets)
      expect(transfers.length).toBeLessThanOrEqual(members.length - 1)
      expect(suggestTransfers(nets)).toEqual(transfers)
      const after = memberBalances(
        input(
          expenses,
          transfers.map((t) => ({ ...t, amount: { amount: t.amount, currency: 'CNY' }, status: 'confirmed' })),
        ),
      )
      expect(after.every((b) => b.net === 0)).toBe(true)
    }
  })

  it('leaves personal expenses and unconvertible ones out of the shared balances', () => {
    const personal: LedgerExpense = {
      amount: yen(5000),
      charged: null,
      payers: [{ member_id: 'a', amount: 5000 }],
      split: { mode: 'personal', parts: [{ member_id: 'a' }] },
      tax_refund: null,
    }
    const euro: LedgerExpense = {
      ...personal,
      amount: { amount: 900, currency: 'EUR' },
      split: { mode: 'equal', parts: [] },
    }
    const balances = memberBalances(input([personal, euro]))
    expect(balances.every((b) => b.paid === 0 && b.owed === 0 && b.net === 0)).toBe(true)
  })

  it('uses the charged amount instead of the rate', () => {
    const e: LedgerExpense = {
      amount: yen(10000),
      charged: { amount: 50000, currency: 'CNY' },
      payers: [{ member_id: 'a', amount: 10000 }],
      split: { mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }] },
      tax_refund: null,
    }
    expect(effectiveOf(e, 'CNY', rates)).toEqual({ amount: 50000, currency: 'CNY' })
    const [a, b] = memberBalances(input([e]))
    expect(a).toMatchObject({ paid: 50000, owed: 25000, net: 25000 })
    expect(b).toMatchObject({ paid: 0, owed: 25000, net: -25000 })
  })

  it('a refund that arrived lowers the effective amount and is credited to the payer', () => {
    const refund: TaxRefund = {
      status: 'customs_confirmed',
      passport_member_id: 'b',
      store: '星原工坊',
      purchase_date: '2026-12-30',
      tax_rate: '0.10',
      tax_included: yen(22000),
      estimated_refund: yen(2000),
      refunded: null,
      refund_method: null,
      hints: [],
    }
    const e: LedgerExpense = {
      amount: yen(22000),
      charged: null,
      payers: [{ member_id: 'a', amount: 22000 }],
      split: { mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }] },
      tax_refund: refund,
    }
    const before = memberBalances(input([e]))
    expect(effectiveOf(e, 'CNY', rates)?.amount).toBe(106700)
    expect(before[0]).toMatchObject({ paid: 106700, owed: 53350, net: 53350, pending_refunds: 9700 })

    const done: LedgerExpense = { ...e, tax_refund: { ...refund, status: 'refunded', refunded: yen(1800) } }
    // 22,000 − 1,800 = 20,200 JPY → 979.70 CNY, split 489.85 each.
    expect(effectiveOf(done, 'CNY', rates)?.amount).toBe(97970)
    const after = memberBalances(input([done]))
    expect(after[0]).toMatchObject({ paid: 97970, owed: 48985, net: 48985, pending_refunds: 0 })
    expect(after[1]).toMatchObject({ paid: 0, owed: 48985, net: -48985 })
    // Even when the passport is someone else's, the payer is the one who gets it back.
    expect(after[1]?.paid).toBe(0)
  })

  it('keeps the card charge when a refund that arrived has no rate yet, and takes it off once it has one', () => {
    const refund: TaxRefund = {
      status: 'refunded',
      passport_member_id: 'a',
      store: '星原工坊',
      purchase_date: '2026-12-30',
      tax_rate: '0.10',
      tax_included: { amount: 11000, currency: 'KRW' },
      estimated_refund: { amount: 1000, currency: 'KRW' },
      refunded: { amount: 1000, currency: 'KRW' },
      refund_method: null,
      hints: [],
    }
    const charged: LedgerExpense = {
      amount: { amount: 11000, currency: 'KRW' },
      charged: { amount: 9000, currency: 'CNY' },
      payers: [{ member_id: 'a', amount: 11000 }],
      split: { mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }] },
      tax_refund: refund,
    }
    // No KRW rate: the 90.00 CNY charge counts, the refund waits.
    expect(effectiveOf(charged, 'CNY', rates)).toEqual({ amount: 9000, currency: 'CNY' })
    expect(fullyPriced(charged, 'CNY', rates)).toBe(false)
    expect(memberBalances(input([charged]))[0]).toMatchObject({ paid: 9000, owed: 4500, net: 4500 })
    // With a rate, the refund comes off: 1,000 KRW × 0.005 = 5.00 CNY.
    const withKrw = rateMap([{ currency: 'KRW', rate: '0.005' }])
    expect(effectiveOf(charged, 'CNY', withKrw)).toEqual({ amount: 8500, currency: 'CNY' })
    expect(fullyPriced(charged, 'CNY', withKrw)).toBe(true)
    // Without a charge in the settle currency nothing is known.
    const uncharged = { ...charged, charged: null }
    expect(effectiveOf(uncharged, 'CNY', rates)).toBeNull()
    expect(fullyPriced(uncharged, 'CNY', rates)).toBe(false)
  })

  it('splits exact amounts exactly when no conversion is needed, and in proportion when it is', () => {
    const e: LedgerExpense = {
      amount: { amount: 6000, currency: 'CNY' },
      charged: null,
      payers: [{ member_id: 'a', amount: 6000 }],
      split: {
        mode: 'exact',
        parts: [
          { member_id: 'a', amount: 2000 },
          { member_id: 'b', amount: 2500 },
          { member_id: 'c', amount: 1500 },
        ],
      },
      tax_refund: null,
    }
    expect(memberBalances(input([e])).map((b) => b.owed)).toEqual([2000, 2500, 1500, 0])
    const inYen = { ...e, amount: yen(6000), payers: [{ member_id: 'a', amount: 6000 }] }
    // 6,000 JPY → 291.00 CNY; 2000:2500:1500 → 97.00, 121.25, 72.75
    expect(memberBalances(input([inYen])).map((b) => b.owed)).toEqual([9700, 12125, 7275, 0])
  })

  it('credits two payers in proportion to what each put down', () => {
    const e: LedgerExpense = {
      amount: { amount: 10000, currency: 'CNY' },
      charged: null,
      payers: [
        { member_id: 'a', amount: 7000 },
        { member_id: 'b', amount: 3000 },
      ],
      split: { mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }] },
      tax_refund: null,
    }
    expect(memberBalances(input([e])).map((b) => b.net)).toEqual([2000, -2000, 0, 0])
  })
})

describe('tax refund estimates', () => {
  it('takes the tax out of a tax-included price, rounding down', () => {
    expect(estimateRefund(yen(22000), '0.10')).toEqual(yen(2000))
    expect(estimateRefund(yen(4620), '0.10')).toEqual(yen(420))
    expect(estimateRefund(yen(1080), '0.08')).toEqual(yen(80))
    expect(estimateRefund(yen(1000), '0.10')).toEqual(yen(90))
    expect(taxExcluded(yen(4620), '0.10')).toEqual(yen(4200))
  })
})
