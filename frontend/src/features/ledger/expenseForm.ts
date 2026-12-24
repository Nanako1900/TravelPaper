import { z } from 'zod'
import type { ExpenseFields, ExpensePatch } from '@/api/expenses'
import type { Expense, Id, ItemType, Money, SplitMode } from '@/api/types'
import { copy } from '@/copy'
import { sameValue } from '@/lib/equal'
import { currencyDecimals, minorToDecimalString, parseMoney } from '@/lib/money'
import { estimateRefund } from './engine'

const t = copy.ledger.sheet

export const SPLIT_MODES: SplitMode[] = ['equal', 'subset', 'shares', 'exact', 'personal']
export const CATEGORIES: ItemType[] = ['food', 'stay', 'transport', 'sight', 'shop', 'other']
export const TAX_RATES = ['0.10', '0.08'] as const

/** What the 记一笔 sheet needs to know about the book and the viewer. */
export interface FormContext {
  me: Id
  /**
   * Active members in join order. When editing, also anyone who has left but
   * is still in this expense's split or payers: their part stays (B10).
   */
  people: Id[]
  localCurrency: string
  settleCurrency: string
  /** Today at the destination. */
  today: string
}

/** Things another page may fill in: 记这一项的花费 (product design §6.1). */
export interface ExpensePrefill {
  description?: string
  /** Empty or everyone = split among all. */
  participants?: Id[]
  category?: ItemType
  item_id?: Id | null
  booking_id?: Id | null
  amount?: Money | null
  taxRefund?: boolean
}

export const expenseSchema = z
  .object({
    amount: z.string(),
    currency: z.string(),
    /** The book's settle currency, carried along so 实际扣款 is read in it. */
    settle: z.string(),
    description: z.string(),
    payer: z.string(),
    date: z.string(),
    category: z.string(),
    mode: z.enum(['equal', 'subset', 'shares', 'exact', 'personal']),
    subset: z.array(z.string()),
    shares: z.record(z.string(), z.string()),
    exact: z.record(z.string(), z.string()),
    secondPayer: z.string(),
    secondAmount: z.string(),
    charged: z.string(),
    taxRefund: z.boolean(),
    trPassport: z.string(),
    trStore: z.string(),
    trDate: z.string(),
    trRate: z.enum(TAX_RATES),
    trIncluded: z.string(),
    trEstimate: z.string(),
    trMethod: z.string(),
  })
  .superRefine((v, ctx) => {
    for (const [path, message] of formIssues(v)) ctx.addIssue({ code: 'custom', path: path.split('.'), message })
  })

export type ExpenseFormValues = z.infer<typeof expenseSchema>

const parse = (text: string, currency: string) => (text.trim() ? parseMoney(text, currency) : null)
const invalidAmount = (currency: string) => t.amountInvalid(currencyDecimals(currency))

/** The difference between the typed exact amounts and the total: positive = still missing. */
export function exactGap(v: Pick<ExpenseFormValues, 'amount' | 'currency' | 'exact'>): number | null {
  const total = parse(v.amount, v.currency)
  if (total === null) return null
  let sum = 0
  for (const text of Object.values(v.exact)) {
    if (!text.trim()) continue
    const n = parseMoney(text, v.currency)
    if (n === null) return null
    sum += n
  }
  return total - sum
}

function splitIssues(v: ExpenseFormValues): [string, string][] {
  const out: [string, string][] = []
  if (v.mode === 'subset' && v.subset.length === 0) out.push(['subset', t.subsetRequired])
  if (v.mode === 'shares') {
    const entries = Object.entries(v.shares).filter(([, s]) => s.trim())
    for (const [id, s] of entries) if (!/^\d{1,4}$/.test(s.trim())) out.push([`shares.${id}`, t.sharesInvalid])
    if (!entries.some(([, s]) => Number(s) > 0)) out.push(['shares', t.sharesRequired])
  }
  if (v.mode === 'exact') {
    for (const [id, s] of Object.entries(v.exact))
      if (s.trim() && parseMoney(s, v.currency) === null) out.push([`exact.${id}`, invalidAmount(v.currency)])
    const gap = exactGap(v)
    if (gap !== null && gap !== 0) out.push(['exact', t.exactMismatch])
  }
  return out
}

function moreIssues(v: ExpenseFormValues, total: number | null): [string, string][] {
  const out: [string, string][] = []
  if (v.mode !== 'personal' && v.secondPayer) {
    const second = parse(v.secondAmount, v.currency)
    if (v.secondPayer === v.payer) out.push(['secondPayer', t.secondPayerSame])
    if (second === null || second <= 0 || (total !== null && second >= total))
      out.push(['secondAmount', t.secondAmountInvalid])
  }
  if (v.currency !== v.settle && v.charged.trim() && !(parse(v.charged, v.settle) ?? 0))
    out.push(['charged', t.chargedInvalid])
  return out
}

function taxIssues(v: ExpenseFormValues): [string, string][] {
  if (!v.taxRefund) return []
  const out: [string, string][] = []
  if (!v.trStore.trim()) out.push(['trStore', t.storeRequired])
  if (v.trStore.trim().length > 80) out.push(['trStore', t.storeTooLong])
  if (!v.trDate) out.push(['trDate', t.dateRequired])
  if (!v.trIncluded.trim()) out.push(['trIncluded', t.taxIncludedRequired])
  else if (!parse(v.trIncluded, v.currency)) out.push(['trIncluded', invalidAmount(v.currency)])
  if (v.trEstimate.trim() && parse(v.trEstimate, v.currency) === null) out.push(['trEstimate', t.estimateInvalid])
  if (v.trMethod.length > 80) out.push(['trMethod', t.methodTooLong])
  return out
}

/** Every problem at once, so the person sees them all (zod skips refinements after a field fails). */
export function formIssues(v: ExpenseFormValues): [string, string][] {
  const out: [string, string][] = []
  const total = parse(v.amount, v.currency)
  if (!v.amount.trim()) out.push(['amount', t.amountRequired])
  else if (!total) out.push(['amount', invalidAmount(v.currency)])
  if (v.description.trim().length > 200) out.push(['description', t.descriptionTooLong])
  if (!v.date) out.push(['date', t.dateRequired])
  return [...out, ...splitIssues(v), ...moreIssues(v, total), ...taxIssues(v)]
}

const text = (m: Money | null | undefined) => (m ? minorToDecimalString(m.amount, m.currency) : '')

/** Fresh values: local currency, paid by me, everyone, today (product design §6.1). */
export function blankValues(ctx: FormContext, prefill: ExpensePrefill = {}): ExpenseFormValues {
  const who = prefill.participants?.filter((id) => ctx.people.includes(id)) ?? []
  const partial = who.length > 0 && who.length < ctx.people.length
  const amount = prefill.amount ?? null
  return {
    amount: text(amount),
    currency: amount?.currency ?? ctx.localCurrency,
    settle: ctx.settleCurrency,
    description: prefill.description ?? '',
    payer: ctx.me,
    date: ctx.today,
    category: prefill.category ?? '',
    mode: partial ? 'subset' : 'equal',
    subset: partial ? who : [...ctx.people],
    shares: Object.fromEntries(ctx.people.map((id) => [id, '1'])),
    exact: Object.fromEntries(ctx.people.map((id) => [id, ''])),
    secondPayer: '',
    secondAmount: '',
    charged: '',
    taxRefund: prefill.taxRefund ?? false,
    trPassport: ctx.me,
    trStore: '',
    trDate: ctx.today,
    trRate: '0.10',
    trIncluded: '',
    trEstimate: '',
    trMethod: '',
  }
}

/** An existing expense as form values. */
export function expenseValues(e: Expense, ctx: FormContext): ExpenseFormValues {
  const base = blankValues(ctx)
  const [first, second] = e.payers
  const ids = e.split.parts.map((p) => p.member_id)
  const tr = e.tax_refund
  const cur = e.amount.currency
  return {
    ...base,
    amount: text(e.amount),
    currency: cur,
    description: e.description ?? '',
    payer: first?.member_id ?? ctx.me,
    date: e.date,
    category: e.category,
    mode: e.split.mode,
    subset: e.split.mode === 'equal' ? [...ctx.people] : ids,
    shares: {
      ...Object.fromEntries(ctx.people.map((id) => [id, e.split.mode === 'shares' ? '0' : '1'])),
      ...Object.fromEntries(e.split.parts.map((p) => [p.member_id, String(p.shares ?? 1)])),
    },
    exact: {
      ...base.exact,
      ...Object.fromEntries(
        e.split.parts.map((p) => [p.member_id, p.amount === undefined ? '' : minorToDecimalString(p.amount, cur)]),
      ),
    },
    secondPayer: second?.member_id ?? '',
    secondAmount: second ? minorToDecimalString(second.amount, cur) : '',
    charged: text(e.charged),
    taxRefund: Boolean(tr),
    trPassport: tr?.passport_member_id ?? first?.member_id ?? ctx.me,
    trStore: tr?.store ?? '',
    trDate: tr?.purchase_date ?? e.date,
    trRate: tr?.tax_rate === '0.08' ? '0.08' : '0.10',
    trIncluded: text(tr?.tax_included),
    trEstimate: text(tr?.estimated_refund),
    trMethod: tr?.refund_method ?? '',
  }
}

/** The refund the tax rate gives for the typed tax-included price, or null while it is not a number. */
export function computedRefund(v: Pick<ExpenseFormValues, 'trIncluded' | 'trRate' | 'currency'>): Money | null {
  const included = parse(v.trIncluded, v.currency)
  return included ? estimateRefund({ amount: included, currency: v.currency }, v.trRate) : null
}

function splitOf(v: ExpenseFormValues, ctx: FormContext): ExpenseFields['split'] {
  switch (v.mode) {
    case 'equal':
      return { mode: 'equal', parts: ctx.people.map((member_id) => ({ member_id })) }
    case 'subset':
      return {
        mode: 'subset',
        parts: ctx.people.filter((id) => v.subset.includes(id)).map((member_id) => ({ member_id })),
      }
    case 'shares':
      return {
        mode: 'shares',
        parts: ctx.people
          .filter((id) => Number(v.shares[id] ?? 0) > 0)
          .map((member_id) => ({ member_id, shares: Number(v.shares[member_id]) })),
      }
    case 'exact':
      return {
        mode: 'exact',
        parts: ctx.people
          .map((member_id) => ({ member_id, amount: parse(v.exact[member_id] ?? '', v.currency) ?? 0 }))
          .filter((p) => p.amount > 0),
      }
    case 'personal':
      return { mode: 'personal', parts: [{ member_id: ctx.me }] }
  }
}

function payersOf(v: ExpenseFormValues, ctx: FormContext, total: number): ExpenseFields['payers'] {
  if (v.mode === 'personal') return [{ member_id: ctx.me, amount: total }]
  const second = v.secondPayer ? (parse(v.secondAmount, v.currency) ?? 0) : 0
  if (!second) return [{ member_id: v.payer, amount: total }]
  return [
    { member_id: v.payer, amount: total - second },
    { member_id: v.secondPayer, amount: second },
  ]
}

function taxRefundOf(v: ExpenseFormValues, previous: Expense['tax_refund']): ExpenseFields['tax_refund'] {
  if (!v.taxRefund) return null
  const included = { amount: parse(v.trIncluded, v.currency) ?? 0, currency: v.currency }
  const typed = parse(v.trEstimate, v.currency)
  const estimated = typed === null ? computedRefund(v) : { amount: typed, currency: v.currency }
  return {
    status: previous?.status ?? 'pending_customs',
    passport_member_id: v.trPassport,
    store: v.trStore.trim(),
    purchase_date: v.trDate,
    tax_rate: v.trRate,
    tax_included: included,
    estimated_refund: estimated ?? { amount: 0, currency: v.currency },
    refunded: previous?.refunded ?? null,
    refund_method: v.trMethod.trim() || null,
  }
}

/**
 * Validated form values → the expense's fields. Personal: paid by me alone.
 * 实际扣款 only when the currency is not the settle currency.
 */
export function toFields(
  v: ExpenseFormValues,
  ctx: FormContext,
  link: Pick<ExpenseFields, 'item_id' | 'booking_id'>,
  previous: Expense | null = null,
): ExpenseFields {
  const total = parse(v.amount, v.currency) ?? 0
  const charged = v.currency !== ctx.settleCurrency ? parse(v.charged, ctx.settleCurrency) : null
  return {
    date: v.date,
    description: v.description.trim() || null,
    category: (v.category || 'other') as ItemType,
    amount: { amount: total, currency: v.currency },
    charged: charged ? { amount: charged, currency: ctx.settleCurrency } : null,
    payers: payersOf(v, ctx, total),
    split: splitOf(v, ctx),
    item_id: link.item_id,
    booking_id: link.booking_id,
    tax_refund: taxRefundOf(v, previous?.tax_refund ?? null),
  }
}

/** The stored fields of an expense, without computed ones, to compare against. */
function storedFields(e: Expense): ExpenseFields {
  const tr = e.tax_refund
  return {
    date: e.date,
    description: e.description,
    category: e.category,
    amount: e.amount,
    charged: e.charged,
    payers: e.payers,
    split: e.split,
    item_id: e.item_id,
    booking_id: e.booking_id,
    tax_refund: tr
      ? {
          status: tr.status,
          passport_member_id: tr.passport_member_id,
          store: tr.store,
          purchase_date: tr.purchase_date,
          tax_rate: tr.tax_rate,
          tax_included: tr.tax_included,
          estimated_refund: tr.estimated_refund,
          refunded: tr.refunded,
          refund_method: tr.refund_method,
        }
      : null,
  }
}

const SPLIT_KEYS = ['mode', 'subset', 'shares', 'exact'] as const

/** Did the person touch 算谁的 at all? Compared with the values the expense opened with. */
export function splitTouched(initial: ExpenseFormValues, now: ExpenseFormValues): boolean {
  return SPLIT_KEYS.some((k) => !sameValue(initial[k], now[k]))
}

/** What counts as one 退税 field: the estimate comes from the price and the rate, so the three go together. */
const REFUND_FIELDS = [
  ['passport_member_id'],
  ['store'],
  ['purchase_date'],
  ['tax_rate', 'tax_included', 'estimated_refund'],
  ['refund_method'],
] as const

/**
 * What I changed in 退税, for `on`, the 退税 stored now. The status and what arrived are not on the form:
 * they are sent only when there is no 退税 to keep them from.
 */
function refundPatch(
  seen: ExpenseFields['tax_refund'],
  next: ExpenseFields['tax_refund'],
  on: Expense['tax_refund'],
): ExpensePatch['tax_refund'] {
  if (!next || !on) return next
  const keys = REFUND_FIELDS.filter((f) => f.some((k) => !sameValue(next[k], seen?.[k]))).flat()
  return Object.fromEntries(keys.map((k) => [k, next[k]]))
}

/**
 * Only what I changed since `e`, the expense the form was filled from (JSON
 * Merge Patch), so "还是用我的" re-applies just my edits over `on`, the
 * expense stored now. Compared by value, never by key order. When the split
 * was not touched, the stored split is kept as it is and not sent (a member
 * who has left keeps their part).
 */
export function editPatch(e: Expense, next: ExpenseFields, keepSplit = false, on: Expense = e): ExpensePatch {
  const old = storedFields(e) as unknown as Record<string, unknown>
  const fields: ExpenseFields = keepSplit ? { ...next, split: e.split } : next
  const patch: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(fields)) {
    if (!sameValue(value, old[key] ?? null)) patch[key] = value
  }
  // Payers follow the amount: send both together so the server checks them as one.
  if ('amount' in patch || 'payers' in patch) Object.assign(patch, { amount: next.amount, payers: next.payers })
  if ('amount' in patch && fields.split.mode === 'exact') patch.split = fields.split
  if ('tax_refund' in patch) patch.tax_refund = refundPatch(storedFields(e).tax_refund, next.tax_refund, on.tax_refund)
  return patch as ExpensePatch
}
