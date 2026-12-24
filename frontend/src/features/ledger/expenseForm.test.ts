import { describe, expect, it } from 'vitest'
import type { Expense } from '@/api/types'
import {
  blankValues,
  computedRefund,
  editPatch,
  splitTouched,
  exactGap,
  expenseValues,
  formIssues,
  toFields,
  type ExpenseFormValues,
  type FormContext,
} from './expenseForm'

const ctx: FormContext = {
  me: 'a',
  people: ['a', 'b', 'c'],
  localCurrency: 'JPY',
  settleCurrency: 'CNY',
  today: '2026-12-28',
}
const link = { item_id: null, booking_id: null }
const values = (patch: Partial<ExpenseFormValues>): ExpenseFormValues => ({ ...blankValues(ctx), ...patch })
const issues = (v: ExpenseFormValues) => formIssues(v).map(([path]) => path)

describe('expense form', () => {
  it('defaults to the local currency, me, everyone, today (product design §6.1)', () => {
    const v = blankValues(ctx)
    expect(v).toMatchObject({ currency: 'JPY', payer: 'a', mode: 'equal', date: '2026-12-28', taxRefund: false })
    expect(issues(v)).toEqual(['amount'])
    expect(issues(values({ amount: '3300' }))).toEqual([])
  })

  it('prefills an item: its title, and a subset when only some people go', () => {
    const v = blankValues(ctx, { description: '手作工坊', participants: ['a', 'c'], category: 'shop' })
    expect(v).toMatchObject({ description: '手作工坊', mode: 'subset', subset: ['a', 'c'], category: 'shop' })
    expect(blankValues(ctx, { participants: [] }).mode).toBe('equal')
    expect(blankValues(ctx, { participants: ['a', 'b', 'c'] }).mode).toBe('equal')
  })

  it('turns each split mode into the contract shape', () => {
    const f = (patch: Partial<ExpenseFormValues>) => toFields(values({ amount: '6000', ...patch }), ctx, link).split
    expect(f({})).toEqual({ mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }, { member_id: 'c' }] })
    expect(f({ mode: 'subset', subset: ['c', 'a'] })).toEqual({
      mode: 'subset',
      parts: [{ member_id: 'a' }, { member_id: 'c' }],
    })
    expect(f({ mode: 'shares', shares: { a: '2', b: '0', c: '1' } })).toEqual({
      mode: 'shares',
      parts: [
        { member_id: 'a', shares: 2 },
        { member_id: 'c', shares: 1 },
      ],
    })
    expect(f({ mode: 'exact', exact: { a: '1000', b: '', c: '5000' } })).toEqual({
      mode: 'exact',
      parts: [
        { member_id: 'a', amount: 1000 },
        { member_id: 'c', amount: 5000 },
      ],
    })
    expect(f({ mode: 'personal', payer: 'b' })).toEqual({ mode: 'personal', parts: [{ member_id: 'a' }] })
  })

  it('checks exact amounts against the total, in minor units', () => {
    const v = values({ amount: '100.50', currency: 'CNY', mode: 'exact', exact: { a: '50.25', b: '50.20', c: '' } })
    expect(exactGap(v)).toBe(5)
    expect(issues(v)).toContain('exact')
    expect(issues({ ...v, exact: { a: '50.25', b: '50.25', c: '' } })).toEqual([])
  })

  it('splits the payment between two payers and personal is always paid by me', () => {
    const two = toFields(values({ amount: '300', currency: 'CNY', secondPayer: 'b', secondAmount: '100' }), ctx, link)
    expect(two.payers).toEqual([
      { member_id: 'a', amount: 20000 },
      { member_id: 'b', amount: 10000 },
    ])
    expect(issues(values({ amount: '300', secondPayer: 'b', secondAmount: '300' }))).toContain('secondAmount')
    expect(issues(values({ amount: '300', secondPayer: 'a', secondAmount: '10' }))).toContain('secondPayer')
    const personal = toFields(
      values({ amount: '300', mode: 'personal', payer: 'b', secondPayer: 'b', secondAmount: '1' }),
      ctx,
      link,
    )
    expect(personal.payers).toEqual([{ member_id: 'a', amount: 300 }])
  })

  it('keeps 实际扣款 only for a foreign currency, in the settle currency', () => {
    expect(toFields(values({ amount: '10000', charged: '500' }), ctx, link).charged).toEqual({
      amount: 50000,
      currency: 'CNY',
    })
    expect(toFields(values({ amount: '100', currency: 'CNY', charged: '500' }), ctx, link).charged).toBeNull()
  })

  it('estimates the refund from the tax-included price and the rate', () => {
    expect(computedRefund({ trIncluded: '22000', trRate: '0.10', currency: 'JPY' })).toEqual({
      amount: 2000,
      currency: 'JPY',
    })
    expect(computedRefund({ trIncluded: '', trRate: '0.10', currency: 'JPY' })).toBeNull()
  })

  it('round-trips an expense and patches only what changed', () => {
    const e: Expense = {
      id: 'e1',
      book_id: 'b',
      version: 3,
      created_at: '',
      updated_at: '',
      updated_by_member_id: 'b',
      date: '2026-12-28',
      description: '晚饭',
      category: 'food',
      amount: { amount: 12600, currency: 'JPY' },
      charged: null,
      payers: [{ member_id: 'c', amount: 12600 }],
      split: { mode: 'subset', parts: [{ member_id: 'a' }, { member_id: 'c' }] },
      item_id: 'i4',
      booking_id: null,
      tax_refund: null,
      effective: { amount: 61110, currency: 'CNY' },
      attachment_ids: [],
    }
    const v = expenseValues(e, ctx)
    expect(editPatch(e, toFields(v, ctx, { item_id: 'i4', booking_id: null }, e))).toEqual({})
    expect(
      editPatch(e, toFields({ ...v, description: '河边晚饭' }, ctx, { item_id: 'i4', booking_id: null }, e)),
    ).toEqual({
      description: '河边晚饭',
    })
    expect(editPatch(e, toFields({ ...v, amount: '13000' }, ctx, { item_id: 'i4', booking_id: null }, e))).toEqual({
      amount: { amount: 13000, currency: 'JPY' },
      payers: [{ member_id: 'c', amount: 13000 }],
    })
    // The server's key order is not a change.
    const reordered: Expense = { ...e, amount: { currency: 'JPY', amount: 12600 } as Expense['amount'] }
    expect(editPatch(reordered, toFields(v, ctx, { item_id: 'i4', booking_id: null }, e))).toEqual({})
  })

  it('keeps the stored split when 算谁的 was not touched (someone in it has left)', () => {
    const e: Expense = {
      id: 'e2',
      book_id: 'b',
      version: 1,
      created_at: '',
      updated_at: '',
      updated_by_member_id: 'a',
      date: '2026-12-28',
      description: '晚饭',
      category: 'food',
      amount: { amount: 9000, currency: 'JPY' },
      charged: null,
      payers: [{ member_id: 'a', amount: 9000 }],
      split: { mode: 'subset', parts: [{ member_id: 'a' }, { member_id: 'gone' }] },
      item_id: null,
      booking_id: null,
      tax_refund: null,
      effective: null,
      attachment_ids: [],
    }
    const initial = expenseValues(e, ctx)
    const now = { ...initial, description: '河边晚饭' }
    expect(splitTouched(initial, now)).toBe(false)
    const fields = toFields(now, ctx, { item_id: null, booking_id: null }, e)
    expect(editPatch(e, fields, true)).toEqual({ description: '河边晚饭' })
    expect(splitTouched(initial, { ...now, subset: ['a'] })).toBe(true)
  })
})

describe('退税 on top of what someone else changed', () => {
  const refund: NonNullable<Expense['tax_refund']> = {
    status: 'pending_customs',
    passport_member_id: 'a',
    store: '雾川药妆',
    purchase_date: '2026-12-28',
    tax_rate: '0.10',
    tax_included: { amount: 2200, currency: 'JPY' },
    estimated_refund: { amount: 200, currency: 'JPY' },
    refunded: null,
    refund_method: null,
    hints: [],
  }
  const seen: Expense = {
    id: 'e3',
    book_id: 'b',
    version: 1,
    created_at: '',
    updated_at: '',
    updated_by_member_id: 'a',
    date: '2026-12-28',
    description: '药妆',
    category: 'shop',
    amount: { amount: 2200, currency: 'JPY' },
    charged: null,
    payers: [{ member_id: 'a', amount: 2200 }],
    split: { mode: 'equal', parts: [{ member_id: 'a' }, { member_id: 'b' }, { member_id: 'c' }] },
    item_id: null,
    booking_id: null,
    tax_refund: refund,
    effective: null,
    attachment_ids: [],
  }
  const patch = (from: Expense, on: Expense, mine: Partial<ExpenseFormValues>) =>
    editPatch(from, toFields({ ...expenseValues(from, ctx), ...mine }, ctx, link, from), true, on).tax_refund

  it('the price, the rate and the estimate go together', () => {
    expect(patch(seen, seen, { trIncluded: '1100', trEstimate: '100' })).toEqual({
      tax_rate: '0.10',
      tax_included: { amount: 1100, currency: 'JPY' },
      estimated_refund: { amount: 100, currency: 'JPY' },
    })
  })

  it('is sent whole when they removed it, and removed when I removed it', () => {
    const { hints: _, ...whole } = refund
    expect(patch(seen, { ...seen, tax_refund: null }, { trStore: '本店' })).toEqual({ ...whole, store: '本店' })
    const confirmed: Expense = { ...seen, tax_refund: { ...refund, status: 'customs_confirmed' } }
    expect(patch(seen, confirmed, { taxRefund: false })).toBeNull()
  })

  it('leaves their status alone when we both added it', () => {
    const before: Expense = { ...seen, tax_refund: null }
    const confirmed: Expense = { ...seen, tax_refund: { ...refund, status: 'customs_confirmed' } }
    const mine = patch(before, confirmed, { taxRefund: true, trStore: '本店', trIncluded: '2200' })
    expect(mine).toMatchObject({ store: '本店' })
    expect(mine).not.toHaveProperty('status')
    expect(mine).not.toHaveProperty('refunded')
  })
})
