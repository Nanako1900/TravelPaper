import type { Currency, Expense, Id, Member, Money, TransferStatus } from '@/api/types'
import { convert, convertedTotal, type RateMap } from './convert'
import { owedShares, paidShares, type OrderedMember } from './shares'

export type LedgerExpense = Pick<Expense, 'amount' | 'charged' | 'payers' | 'split' | 'tax_refund'>
export type LedgerMember = OrderedMember & Pick<Member, 'status'>

export interface LedgerTransfer {
  from_member_id: Id
  to_member_id: Id
  amount: Money
  status: TransferStatus
}

export interface LedgerInput {
  expenses: readonly LedgerExpense[]
  members: readonly LedgerMember[]
  settle: Currency
  rates: RateMap
  transfers: readonly LedgerTransfer[]
}

/**
 * The expense's actual cost in the settle currency (data-model.md
 * `effective`): converted (or `charged`), minus a refund that has arrived,
 * converted the same way. When the refund has no rate yet but the card
 * charge is in the settle currency, the charge stays: what is known is kept
 * and the refund comes off once its rate is set (backend `calc.Effective`).
 * null when the purchase cannot be converted, or the refund cannot be and
 * there is no such charge.
 */
export function effectiveOf(e: LedgerExpense, settle: Currency, rates: RateMap): Money | null {
  return costOf(e, settle, rates, true)
}

/**
 * Is everything about this expense counted: the purchase and any refund that
 * has arrived (backend `calc.FullyPriced`)? A shared expense that is not
 * keeps the book from being 已结清.
 */
export function fullyPriced(e: LedgerExpense, settle: Currency, rates: RateMap): boolean {
  return costOf(e, settle, rates, false) !== null
}

function costOf(e: LedgerExpense, settle: Currency, rates: RateMap, allowPartial: boolean): Money | null {
  const total = convertedTotal(e, settle, rates)
  if (!total) return null
  const tr = e.tax_refund
  if (tr?.status !== 'refunded' || !tr.refunded) return total
  const back = convert(tr.refunded, settle, rates)
  if (back) return { amount: total.amount - back.amount, currency: settle }
  const charged = e.charged?.currency === settle
  return charged && allowPartial ? total : null
}

/** A refund still on its way, in the settle currency; null when there is none or it cannot be converted. */
export function pendingRefundOf(e: LedgerExpense, settle: Currency, rates: RateMap): Money | null {
  const tr = e.tax_refund
  if (!tr || (tr.status !== 'pending_customs' && tr.status !== 'customs_confirmed')) return null
  return convert(tr.estimated_refund, settle, rates)
}

export interface MemberBalance {
  member_id: Id
  paid: number
  owed: number
  /** paid − owed, plus confirmed transfers sent, minus confirmed transfers received. Positive = 应收. */
  net: number
  pending_refunds: number
}

const activeIds = (members: readonly LedgerMember[]) => members.filter((m) => m.status === 'active').map((m) => m.id)

function addTo(map: Map<Id, number>, id: Id, n: number): void {
  map.set(id, (map.get(id) ?? 0) + n)
}

/**
 * Everyone's paid / owed / net from the shared expenses (personal ones never
 * take part, product design §6.6). Expenses that cannot be converted are left
 * out; the page says so. Only confirmed transfers move a net: a transfer is
 * settled when both steps are done (§6.4).
 */
export function memberBalances({ expenses, members, settle, rates, transfers }: LedgerInput): MemberBalance[] {
  const paid = new Map<Id, number>()
  const owed = new Map<Id, number>()
  const pending = new Map<Id, number>()
  const everyone = activeIds(members)
  for (const e of expenses) {
    if (e.split.mode === 'personal') continue
    const eff = effectiveOf(e, settle, rates)
    if (!eff) continue
    for (const [id, n] of owedShares(e, eff.amount, members, everyone)) addTo(owed, id, n)
    for (const [id, n] of paidShares(e, eff.amount, members)) addTo(paid, id, n)
    const p = pendingRefundOf(e, settle, rates)
    if (p) for (const [id, n] of paidShares(e, p.amount, members)) addTo(pending, id, n)
  }
  const moved = new Map<Id, number>()
  for (const t of transfers) {
    if (t.status !== 'confirmed') continue
    addTo(moved, t.from_member_id, t.amount.amount)
    addTo(moved, t.to_member_id, -t.amount.amount)
  }
  return members.map((m) => {
    const p = paid.get(m.id) ?? 0
    const o = owed.get(m.id) ?? 0
    return {
      member_id: m.id,
      paid: p,
      owed: o,
      net: p - o + (moved.get(m.id) ?? 0),
      pending_refunds: pending.get(m.id) ?? 0,
    }
  })
}

/** Who should pay next: the active member who has paid least so far; ties go by join order. */
export function suggestedPayer(balances: readonly MemberBalance[], members: readonly LedgerMember[]): Id | null {
  const active = members.filter((m) => m.status === 'active').sort((a, b) => a.order - b.order)
  if (active.length < 2) return null
  const paidOf = (id: Id) => balances.find((b) => b.member_id === id)?.paid ?? 0
  let best: Id | null = null
  for (const m of active) if (best === null || paidOf(m.id) < paidOf(best)) best = m.id
  return best
}
