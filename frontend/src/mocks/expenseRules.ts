/**
 * Validation for expense writes in the mock backend, as the contract
 * describes it: 400 `invalid_request` with the fields, 422 `rule_violation`
 * with the rule when the shape is fine but the money does not add up.
 */
import type { Book, Expense, Id, Member, Money, Payer, Split, SplitPart, TaxRefund } from '@/api/types'
import { todayIn } from '@/lib/time'
import type { RuleName } from './http'

export type RuleResult<T> = { ok: T } | { invalid: string[] } | { rule: RuleName }

const DATE = /^\d{4}-\d{2}-\d{2}$/
const CURRENCY = /^[A-Z]{3}$/
const CATEGORIES = ['transport', 'stay', 'food', 'sight', 'shop', 'other'] as const
const MODES = ['equal', 'subset', 'shares', 'exact', 'personal'] as const
const STATUSES = ['pending_customs', 'customs_confirmed', 'refunded', 'failed'] as const
const TAX_RATES = ['0.10', '0.08']

type Obj = Record<string, unknown>
const isObj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v)
const posInt = (v: unknown): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v > 0

export function isMoney(v: unknown, allowZero = false): v is Money {
  return (
    isObj(v) &&
    typeof v.amount === 'number' &&
    Number.isSafeInteger(v.amount) &&
    (allowZero ? v.amount >= 0 : v.amount > 0) &&
    typeof v.currency === 'string' &&
    CURRENCY.test(v.currency)
  )
}

const optText = (v: unknown, max: number) => v === null || (typeof v === 'string' && v.length <= max)

/** The fields an expense write may carry (everything else is computed or fixed). */
export const EXPENSE_FIELDS = [
  'date',
  'description',
  'category',
  'amount',
  'charged',
  'payers',
  'split',
  'item_id',
  'booking_id',
  'tax_refund',
] as const

export type ExpenseFields = Pick<Expense, (typeof EXPENSE_FIELDS)[number]>

/** Defaults for a new expense (api.md): today at the destination, paid by me, split among everyone. */
export function newExpenseDefaults(book: Book, members: Member[], amount: Money): ExpenseFields {
  const active = members.filter((m) => m.status === 'active')
  return {
    date: todayIn(book.timezone),
    description: null,
    category: 'other',
    amount,
    charged: null,
    payers: [{ member_id: book.me, amount: amount.amount }],
    split: { mode: 'equal', parts: active.map((m) => ({ member_id: m.id })) },
    item_id: null,
    booking_id: null,
    tax_refund: null,
  }
}

/** JSON Merge Patch over the stored fields; `tax_refund` merges one level down. */
export function mergeExpense(base: ExpenseFields, body: Obj): ExpenseFields {
  const next: Obj = { ...base }
  for (const key of EXPENSE_FIELDS) {
    if (!(key in body)) continue
    const v = body[key]
    next[key] = key === 'tax_refund' && isObj(v) && base.tax_refund ? { ...base.tax_refund, ...v } : v
  }
  // A new total with the old single payer: that payer paid the new total.
  if ('amount' in body && !('payers' in body) && base.payers.length === 1 && isMoney(next.amount)) {
    next.payers = [{ member_id: base.payers[0]?.member_id, amount: next.amount.amount }]
  }
  return next as unknown as ExpenseFields
}

function checkPayers(payers: unknown, amount: Money, ids: Set<Id>): RuleResult<Payer[]> {
  if (!Array.isArray(payers) || payers.length < 1 || payers.length > 2) return { invalid: ['payers'] }
  const ok = payers.every(
    (p) => isObj(p) && typeof p.member_id === 'string' && ids.has(p.member_id) && posInt(p.amount),
  )
  const list = payers as Payer[]
  if (!ok || new Set(list.map((p) => p.member_id)).size !== list.length) return { invalid: ['payers'] }
  if (list.reduce((n, p) => n + p.amount, 0) !== amount.amount) return { rule: 'payers_total' }
  return { ok: list }
}

function checkSplit(split: unknown, amount: Money, ids: Set<Id>, active: Id[]): RuleResult<Split> {
  if (!isObj(split) || !MODES.includes(split.mode as never) || !Array.isArray(split.parts))
    return { invalid: ['split'] }
  const mode = split.mode as Split['mode']
  const parts = split.parts as SplitPart[]
  const known = parts.every((p) => isObj(p) && typeof p.member_id === 'string' && ids.has(p.member_id))
  if (!known || new Set(parts.map((p) => p.member_id)).size !== parts.length) return { invalid: ['split'] }
  if (mode === 'equal' && parts.length === 0) return { ok: { mode, parts: active.map((member_id) => ({ member_id })) } }
  if (mode === 'personal') return { ok: { mode, parts: [] } }
  if (parts.length === 0) return { invalid: ['split'] }
  if (mode === 'shares' && !parts.every((p) => posInt(p.shares))) return { invalid: ['split'] }
  if (mode === 'exact') {
    if (!parts.every((p) => posInt(p.amount))) return { invalid: ['split'] }
    if (parts.reduce((n, p) => n + (p.amount ?? 0), 0) !== amount.amount) return { rule: 'split_total' }
  }
  return { ok: { mode, parts } }
}

function checkTaxRefund(v: unknown, amount: Money, ids: Set<Id>): RuleResult<TaxRefund | null> {
  if (v === null) return { ok: null }
  const bad = { invalid: ['tax_refund'] }
  if (!isObj(v)) return bad
  if (!STATUSES.includes(v.status as never)) return bad
  if (typeof v.passport_member_id !== 'string' || !ids.has(v.passport_member_id)) return bad
  if (typeof v.store !== 'string' || !v.store.trim() || v.store.length > 80) return bad
  if (typeof v.purchase_date !== 'string' || !DATE.test(v.purchase_date)) return bad
  if (typeof v.tax_rate !== 'string' || !TAX_RATES.includes(v.tax_rate)) return bad
  if (!isMoney(v.tax_included) || v.tax_included.currency !== amount.currency || !isMoney(v.estimated_refund, true))
    return bad
  if (v.refunded !== null && v.refunded !== undefined && !isMoney(v.refunded, true)) return bad
  if (!optText(v.refund_method ?? null, 80)) return bad
  if (v.status === 'refunded' && !v.refunded) return { rule: 'refunded_amount_required' }
  if (v.tax_included.amount > amount.amount) return { rule: 'tax_included_exceeds_amount' }
  // What arrived can never be more than the tax-included price.
  if (isObj(v.refunded) && Number(v.refunded.amount) > v.tax_included.amount)
    return { rule: 'tax_refund_exceeds_included' }
  const tr = v as unknown as TaxRefund
  return {
    ok: {
      status: tr.status,
      passport_member_id: tr.passport_member_id,
      store: tr.store.trim(),
      purchase_date: tr.purchase_date,
      tax_rate: tr.tax_rate,
      tax_included: tr.tax_included,
      estimated_refund: tr.estimated_refund,
      refunded: tr.status === 'refunded' ? (tr.refunded ?? null) : null,
      refund_method: tr.refund_method ?? null,
      hints: [],
    },
  }
}

function checkScalars(v: ExpenseFields, book: Book): string[] {
  const bad: string[] = []
  if (!isMoney(v.amount)) bad.push('amount')
  if (typeof v.date !== 'string' || !DATE.test(v.date)) bad.push('date')
  if (!optText(v.description, 200)) bad.push('description')
  if (!CATEGORIES.includes(v.category)) bad.push('category')
  const chargedOk =
    v.charged === null ||
    (isMoney(v.charged) && v.charged.currency === book.settle_currency && v.amount?.currency !== book.settle_currency)
  if (!chargedOk) bad.push('charged')
  if (v.item_id !== null && typeof v.item_id !== 'string') bad.push('item_id')
  if (v.booking_id !== null && typeof v.booking_id !== 'string') bad.push('booking_id')
  return bad
}

/** Check a whole expense (after defaults or a merge) as `viewer`. */
export function validateExpense(v: ExpenseFields, book: Book, members: Member[]): RuleResult<ExpenseFields> {
  const bad = checkScalars(v, book)
  if (bad.length > 0) return { invalid: bad }
  const ids = new Set(members.map((m) => m.id))
  const active = members.filter((m) => m.status === 'active').map((m) => m.id)
  const payers = checkPayers(v.payers, v.amount, ids)
  if (!('ok' in payers)) return payers
  const split = checkSplit(v.split, v.amount, ids, active)
  if (!('ok' in split)) return split
  if (split.ok.mode === 'personal' && (payers.ok.length !== 1 || payers.ok[0]?.member_id !== book.me))
    return { rule: 'personal_is_mine' }
  const taxRefund = checkTaxRefund(v.tax_refund, v.amount, ids)
  if (!('ok' in taxRefund)) return taxRefund
  const parts = split.ok.mode === 'personal' ? [{ member_id: book.me }] : split.ok.parts
  return {
    ok: {
      ...v,
      description: v.description?.trim() || null,
      payers: payers.ok,
      split: { mode: split.ok.mode, parts },
      tax_refund: taxRefund.ok,
    },
  }
}
