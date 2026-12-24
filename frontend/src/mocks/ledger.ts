/**
 * The mock backend's ledger: everything the server computes (data-model.md
 * 计算 fields and 组合结构), built on the money rules in features/ledger/engine
 * so the pages show numbers that follow architecture.md §4.7.
 */
import type {
  Balance,
  BalanceSummary,
  Book,
  Budget,
  BudgetLine,
  Currency,
  Expense,
  Id,
  ItemType,
  Money,
  MoneyRange,
  RateTable,
  Settlement,
  RefundSummary,
  TaxRefund,
  TaxRefundHint,
  TaxRefundOverview,
  Transfer,
} from '@/api/types'
import {
  allocate,
  convert,
  effectiveOf,
  fullyPriced,
  memberBalances,
  owedShares,
  paidShares,
  pendingRefundOf,
  rateMap,
  suggestedPayer,
  suggestTransfers,
  taxExcluded,
  type RateMap,
} from '@/features/ledger/engine'
import { addDays, dateRange } from '@/lib/time'
import { bookMembers, db } from './db'
import type { StoredRate, StoredTransfer } from './fixtures/sampleLedger'

/** Japan's rules as product design §6.8 states them (checked 2026-12-19). */
export const JP_RULES = {
  key: 'jp',
  /** Same shop, same day, tax-excluded. */
  threshold: 5000,
  thresholdCurrency: 'JPY',
  leaveWithinDays: 90,
} as const

// --- who sees what -------------------------------------------------------------

/** Someone else's personal expense is invisible: in lists, by id, in every total (AGENTS.md 红线 5). */
export function canSee(e: Expense, viewer: Id): boolean {
  return e.split.mode !== 'personal' || e.payers[0]?.member_id === viewer
}

export function bookExpenses(bookId: Id): Expense[] {
  return db.expenses.filter((e) => e.book_id === bookId)
}

export function bookRates(bookId: Id): StoredRate[] {
  return db.rates.filter((r) => r.book_id === bookId)
}

export function ratesOf(bookId: Id): RateMap {
  return rateMap(bookRates(bookId))
}

export function bookTransfers(bookId: Id): StoredTransfer[] {
  return db.transfers.filter((t) => t.book_id === bookId)
}

// --- one expense -------------------------------------------------------------

/** Tax-excluded, what this passport bought in this shop that day, among `all` (failed refunds left out). */
function shopDayTotal(tr: TaxRefund, all: Expense[]): number {
  return all.reduce((n, { tax_refund: o }) => {
    const same =
      o &&
      o.status !== 'failed' &&
      o.passport_member_id === tr.passport_member_id &&
      o.store === tr.store &&
      o.purchase_date === tr.purchase_date &&
      o.tax_included.currency === tr.tax_included.currency
    return same ? n + (taxExcluded(o.tax_included, o.tax_rate)?.amount ?? 0) : n
  }, 0)
}

function hintsFor(e: Expense, all: Expense[]): TaxRefundHint[] {
  const tr = e.tax_refund
  if (!tr || tr.status !== 'pending_customs') return []
  const hints: TaxRefundHint[] = []
  const cur = tr.tax_included.currency
  if (cur === JP_RULES.thresholdCurrency) {
    const total = shopDayTotal(tr, all)
    if (total < JP_RULES.threshold) {
      hints.push({
        kind: 'below_threshold',
        store_day_total: { amount: total, currency: cur },
        shortfall: { amount: JP_RULES.threshold - total, currency: cur },
      })
    }
  }
  hints.push({ kind: 'leave_by', date: addDays(tr.purchase_date, JP_RULES.leaveWithinDays) })
  if (e.category === 'food') hints.push({ kind: 'consumable' })
  return hints
}

/** The expense as the API returns it: `effective` and the refund `hints` computed now. */
export function viewExpense(e: Expense, book: Book): Expense {
  const all = bookExpenses(book.id).filter((o) => canSee(o, book.me))
  return {
    ...e,
    effective: effectiveOf(e, book.settle_currency, ratesOf(book.id)),
    tax_refund: e.tax_refund ? { ...e.tax_refund, hints: hintsFor(e, all) } : null,
  }
}

/** Is `member` in this expense: paid for it, or shares it (api.md `member_id` filter)? */
export function involves(e: Expense, member: Id, everyone: Id[]): boolean {
  if (e.payers.some((p) => p.member_id === member)) return true
  if (e.split.mode === 'equal' && e.split.parts.length === 0) return everyone.includes(member)
  return e.split.parts.some((p) => p.member_id === member && (p.shares ?? 1) > 0 && (p.amount ?? 1) > 0)
}

// --- balances and settlement -------------------------------------------------

const money = (amount: number, currency: Currency): Money => ({ amount, currency })

function ledgerInput(book: Book) {
  return {
    expenses: bookExpenses(book.id).filter((e) => e.split.mode !== 'personal'),
    members: bookMembers(book.id),
    settle: book.settle_currency,
    rates: ratesOf(book.id),
    transfers: bookTransfers(book.id),
  }
}

/** Everyone's balance as the engine has it (net: what they are owed). */
export const balancesOf = (book: Book) => memberBalances(ledgerInput(book))

interface RefundAcc {
  transit: number
  below: number
  missing: number
  unknown: number
}

/**
 * Refunds not here yet, as the backend adds them up (`summarizeRefunds`): `shared` judges the threshold by the
 * shared purchases, `mine` (my part as a payer, plus my personal ones) by all I can see. A confirmed one needs no
 * threshold; one with no threshold rule for its currency, or no rate, is only counted.
 */
function refundReport(book: Book) {
  const cur = book.settle_currency
  const rates = ratesOf(book.id)
  const visible = bookExpenses(book.id).filter((e) => canSee(e, book.me))
  const sharedOnly = visible.filter((e) => e.split.mode !== 'personal')
  const blankAcc = (): RefundAcc => ({ transit: 0, below: 0, missing: 0, unknown: 0 })
  const shared = blankAcc()
  const mine = blankAcc()
  const byPayer = new Map<Id, number>()
  let inTransit = 0
  const add = (acc: RefundAcc, reached: boolean, n: number) => {
    if (reached) acc.transit += n
    else acc.below += n
  }
  for (const e of visible) {
    const tr = e.tax_refund
    if (tr?.status !== 'pending_customs' && tr?.status !== 'customs_confirmed') continue
    const pending = tr.status === 'pending_customs'
    const personal = e.split.mode === 'personal'
    const known = !pending || tr.tax_included.currency === JP_RULES.thresholdCurrency
    const amount = known ? pendingRefundOf(e, cur, rates) : null
    if (!amount) {
      const field = known ? 'missing' : 'unknown'
      if (!personal) shared[field]++
      if (personal || e.payers.some((p) => p.member_id === book.me)) mine[field]++
      continue
    }
    const reachedShared = !pending || shopDayTotal(tr, sharedOnly) >= JP_RULES.threshold
    const reachedVisible = !pending || shopDayTotal(tr, visible) >= JP_RULES.threshold
    if (reachedVisible) inTransit += amount.amount
    if (personal) {
      add(mine, reachedVisible, amount.amount)
      continue
    }
    add(shared, reachedShared, amount.amount)
    for (const [id, n] of paidShares(e, amount.amount, bookMembers(book.id))) {
      if (reachedShared) byPayer.set(id, (byPayer.get(id) ?? 0) + n)
      if (id === book.me) add(mine, reachedVisible, n)
    }
  }
  const render = (a: RefundAcc) => ({
    in_transit: money(a.transit, cur),
    below_threshold: money(a.below, cur),
    missing_rate_count: a.missing,
    unknown_threshold_count: a.unknown,
  })
  const summary: RefundSummary = { shared: render(shared), mine: render(mine) }
  return { summary, byPayer, inTransit }
}

export function balanceSummary(book: Book): BalanceSummary {
  const input = ledgerInput(book)
  const cur = book.settle_currency
  const raw = memberBalances(input)
  const refunds = refundReport(book)
  const balances: Balance[] = raw.map((b) => ({
    member_id: b.member_id,
    paid: money(b.paid, cur),
    owed: money(b.owed, cur),
    net: money(b.net, cur),
    pending_refunds: money(refunds.byPayer.get(b.member_id) ?? 0, cur),
  }))
  const mine = raw.find((b) => b.member_id === book.me)
  const myPersonal = bookExpenses(book.id).filter((e) => e.split.mode === 'personal' && canSee(e, book.me))
  const personalSpent = myPersonal.reduce((n, e) => n + (effectiveOf(e, cur, input.rates)?.amount ?? 0), 0)
  return {
    balances,
    my_net: money(mine?.net ?? 0, cur),
    my_spent: money((mine?.owed ?? 0) + personalSpent, cur),
    pending_refunds: money(refunds.inTransit, cur),
    refund_summary: refunds.summary,
    suggested_payer_member_id: input.expenses.length > 0 ? suggestedPayer(raw, input.members) : null,
    settled: isSettled(book),
  }
}

function hasShared(book: Book): boolean {
  return bookExpenses(book.id).some((e) => e.split.mode !== 'personal')
}

/**
 * Settled (backend `ledger.settled`, openapi `Settlement.settled`): there is
 * something shared, every shared expense is fully counted (its purchase and
 * any refund that has arrived — a refund still waiting for its rate keeps
 * the book open), every net is zero, and no transfer waits to be confirmed.
 * Personal expenses never matter.
 */
export function isSettled(book: Book): boolean {
  const input = ledgerInput(book)
  if (!hasShared(book)) return false
  if (input.expenses.some((e) => !fullyPriced(e, input.settle, input.rates))) return false
  if (input.transfers.some((t) => t.status === 'sent')) return false
  return memberBalances(input).every((b) => b.net === 0)
}

/** A stored transfer as openapi `StoredTransfer`: the `Versioned` fields, then the transfer. */
export function viewTransfer(t: StoredTransfer): Transfer {
  return {
    id: t.id,
    book_id: t.book_id,
    version: t.version,
    created_at: t.created_at,
    updated_at: t.updated_at,
    updated_by_member_id: t.updated_by_member_id,
    from_member_id: t.from_member_id,
    to_member_id: t.to_member_id,
    amount: t.amount,
    status: t.status,
  }
}

/**
 * Suggested transfers come from the nets with the marked-but-unconfirmed
 * transfers counted as done, so a transfer in flight is not suggested twice.
 */
export function settlement(book: Book): Settlement {
  const input = ledgerInput(book)
  const order = new Map(input.members.map((m) => [m.id, m.order]))
  const inFlight = new Map<Id, number>()
  for (const t of input.transfers.filter((x) => x.status === 'sent')) {
    inFlight.set(t.from_member_id, (inFlight.get(t.from_member_id) ?? 0) + t.amount.amount)
    inFlight.set(t.to_member_id, (inFlight.get(t.to_member_id) ?? 0) - t.amount.amount)
  }
  const nets = memberBalances(input).map((b) => ({
    member_id: b.member_id,
    net: b.net + (inFlight.get(b.member_id) ?? 0),
    order: order.get(b.member_id) ?? 0,
  }))
  const suggested: Transfer[] = suggestTransfers(nets).map((s) => ({
    id: null,
    version: null,
    from_member_id: s.from_member_id,
    to_member_id: s.to_member_id,
    amount: money(s.amount, book.settle_currency),
    status: 'suggested',
  }))
  const marked = [...input.transfers].sort((a, b) => b.created_at.localeCompare(a.created_at)).map(viewTransfer)
  return { transfers: [...suggested, ...marked], settled: isSettled(book) }
}

// --- rates -------------------------------------------------------------------

export function rateTable(book: Book): RateTable {
  const rates = ratesOf(book.id)
  const missing = new Set<Currency>()
  // Like the backend (payments.Rates): a charge in the settle currency replaces only the purchase's
  // conversion; a refund on its way or arrived still needs its own rate.
  const need = (currency: Currency) => {
    if (currency !== book.settle_currency && !rates.has(currency)) missing.add(currency)
  }
  for (const e of bookExpenses(book.id).filter((x) => canSee(x, book.me))) {
    if (e.charged?.currency !== book.settle_currency) need(e.amount.currency)
    const tr = e.tax_refund
    if (tr?.status === 'pending_customs' || tr?.status === 'customs_confirmed') need(tr.estimated_refund.currency)
    if (tr?.status === 'refunded' && tr.refunded) need(tr.refunded.currency)
  }
  return {
    settle_currency: book.settle_currency,
    rates: bookRates(book.id)
      .sort((a, b) => a.currency.localeCompare(b.currency))
      .map(({ currency, rate, version, updated_by_member_id, updated_at }) => ({
        currency,
        rate,
        version,
        updated_by_member_id,
        updated_at,
      })),
    missing: [...missing].sort(),
  }
}

// --- budget ------------------------------------------------------------------

interface Acc {
  min: number
  max: number
  has: boolean
  actual: number
}

const blank = (): Acc => ({ min: 0, max: 0, has: false, actual: 0 })

function line(a: Acc, cur: Currency): BudgetLine {
  return {
    estimate: a.has ? ({ min: a.min, max: a.max, currency: cur } satisfies MoneyRange) : null,
    actual: money(a.actual, cur),
  }
}

function at<K>(map: Map<K, Acc>, key: K): Acc {
  let a = map.get(key)
  if (!a) map.set(key, (a = blank()))
  return a
}

interface Estimate {
  date: string
  category: ItemType
  range: MoneyRange
  perPerson: boolean
  people: Id[]
}

function estimates(book: Book, everyone: Id[]): Estimate[] {
  const items = db.items
    .filter((i) => i.book_id === book.id && i.estimate)
    .map((i) => ({
      date: i.date,
      category: i.type,
      range: i.estimate as MoneyRange,
      perPerson: i.estimate_per_person,
      people: i.participant_ids.length > 0 ? i.participant_ids : everyone,
    }))
  const legs = db.legs
    .filter((l) => l.book_id === book.id && l.cost)
    .map((l) => ({
      date: l.date,
      category: 'transport' as ItemType,
      range: { min: l.cost?.amount ?? 0, max: l.cost?.amount ?? 0, currency: l.cost?.currency ?? '' },
      perPerson: l.cost_per_person,
      people: everyone,
    }))
  return [...items, ...legs]
}

function addEstimate(budget: Maps, est: Estimate, book: Book, rates: RateMap): void {
  const cur = book.settle_currency
  const min = convert({ amount: est.range.min, currency: est.range.currency }, cur, rates)
  const max = convert({ amount: est.range.max, currency: est.range.currency }, cur, rates)
  if (!min || !max) return
  const n = est.perPerson ? est.people.length : 1
  for (const a of [budget.total, at(budget.day, est.date), at(budget.category, est.category)]) {
    a.min += min.amount * n
    a.max += max.amount * n
    a.has = true
  }
  const mins = est.perPerson
    ? est.people.map(() => min.amount)
    : allocate(
        min.amount,
        est.people.map(() => 1),
      )
  const maxs = est.perPerson
    ? est.people.map(() => max.amount)
    : allocate(
        max.amount,
        est.people.map(() => 1),
      )
  est.people.forEach((id, i) => {
    const a = at(budget.member, id)
    a.min += mins[i] ?? 0
    a.max += maxs[i] ?? 0
    a.has = true
  })
}

interface Maps {
  total: Acc
  day: Map<string, Acc>
  category: Map<ItemType, Acc>
  member: Map<Id, Acc>
}

/**
 * 预算和实际 (product design §6.5): estimates from items and legs (ranges stay
 * ranges), actuals from the shared expenses' `effective`, both in the settle
 * currency. By member, the actual is what that person's share came to.
 * ASSUMPTION: personal expenses stay out of the budget, like out of the balances.
 */
export function budget(book: Book): Budget {
  const members = bookMembers(book.id)
  const everyone = members.filter((m) => m.status === 'active').map((m) => m.id)
  const rates = ratesOf(book.id)
  const cur = book.settle_currency
  const maps: Maps = { total: blank(), day: new Map(), category: new Map(), member: new Map() }
  for (const d of dateRange(book.start_date, book.end_date)) at(maps.day, d)
  for (const est of estimates(book, everyone)) addEstimate(maps, est, book, rates)
  for (const e of bookExpenses(book.id).filter((x) => x.split.mode !== 'personal')) {
    const eff = effectiveOf(e, cur, rates)
    if (!eff) continue
    maps.total.actual += eff.amount
    at(maps.day, e.date).actual += eff.amount
    at(maps.category, e.category).actual += eff.amount
    for (const [id, n] of owedShares(e, eff.amount, members, everyone)) at(maps.member, id).actual += n
  }
  for (const m of members) at(maps.member, m.id)
  const order = new Map(members.map((m) => [m.id, m.order]))
  return {
    total: line(maps.total, cur),
    by_day: [...maps.day.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([date, a]) => ({ date, ...line(a, cur) })),
    by_category: [...maps.category.entries()].map(([category, a]) => ({ category, ...line(a, cur) })),
    by_member: [...maps.member.entries()]
      .sort(([a], [b]) => (order.get(a) ?? 0) - (order.get(b) ?? 0))
      .map(([member_id, a]) => ({ member_id, ...line(a, cur) })),
  }
}

// --- tax refunds -------------------------------------------------------------

/**
 * 退税清单 (product design §6.8). Totals in the currency the tax was paid in
 * (ASSUMPTION: the book's local currency; refunds of other currencies are
 * listed but not added up). The trip's last day is the departure date.
 */
export function taxRefundOverview(book: Book): TaxRefundOverview {
  const cur = book.local_currency
  const mine = bookExpenses(book.id)
    .filter((e) => e.tax_refund && canSee(e, book.me))
    .map((e) => viewExpense(e, book))
    .sort((a, b) => (a.date === b.date ? a.created_at.localeCompare(b.created_at) : a.date.localeCompare(b.date)))
  const sum = (list: Expense[], pick: (e: Expense) => Money | null | undefined) =>
    list.reduce((n, e) => {
      const m = pick(e)
      return m && m.currency === cur ? n + m.amount : n
    }, 0)
  const byStatus = (s: string) => mine.filter((e) => e.tax_refund?.status === s)
  const order = new Map(bookMembers(book.id).map((m) => [m.id, m.order]))
  const passports = [...new Set(mine.map((e) => e.tax_refund?.passport_member_id ?? ''))].sort(
    (a, b) => (order.get(a) ?? 0) - (order.get(b) ?? 0),
  )
  return {
    totals: {
      pending_customs: money(
        sum(byStatus('pending_customs'), (e) => e.tax_refund?.estimated_refund),
        cur,
      ),
      customs_confirmed: money(
        sum(byStatus('customs_confirmed'), (e) => e.tax_refund?.estimated_refund),
        cur,
      ),
      refunded: money(
        sum(byStatus('refunded'), (e) => e.tax_refund?.refunded),
        cur,
      ),
    },
    groups: passports.map((id) => {
      const expenses = mine.filter((e) => e.tax_refund?.passport_member_id === id)
      const live = expenses.filter((e) => e.tax_refund?.status !== 'failed')
      return {
        passport_member_id: id,
        expenses,
        estimated: money(
          sum(live, (e) => e.tax_refund?.estimated_refund),
          cur,
        ),
        refunded: money(
          sum(expenses, (e) => e.tax_refund?.refunded),
          cur,
        ),
      }
    }),
    departure_date: book.end_date,
    rules: JP_RULES.key,
    refund_summary: refundReport(book).summary,
  }
}
