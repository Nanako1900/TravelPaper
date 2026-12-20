import { HttpResponse, http } from 'msw'
import type { Book, Expense } from '@/api/types'
import { isPositiveDecimal } from '@/features/ledger/engine'
import { bookMembers, bumped, commit, db, moveToTrash, viewBook } from '../db'
import {
  EXPENSE_FIELDS,
  isMoney,
  mergeExpense,
  newExpenseDefaults,
  validateExpense,
  type ExpenseFields,
  type RuleResult,
} from '../expenseRules'
import type { StoredRate, StoredTransfer } from '../fixtures/sampleLedger'
import {
  api,
  apiError,
  guardBook,
  guardSession,
  guardVersion,
  guardWrite,
  latency,
  paginate,
  readBody,
  written,
} from '../http'
import { idempotent } from '../idempotency'
import { newId } from '../ids'
import { expensesCsv } from '../ledgerCsv'
import {
  balanceSummary,
  bookExpenses,
  budget,
  canSee,
  involves,
  rateTable,
  settlement,
  taxRefundOverview,
  viewExpense,
  viewTransfer,
} from '../ledger'

/** The book (as the viewer sees it) for a read, or the error response. */
async function readable(bookId: unknown): Promise<{ book: Book } | { error: Response }> {
  await latency()
  const blocked = guardSession()
  if (blocked) return { error: blocked }
  const r = guardBook(String(bookId))
  return 'error' in r ? r : { book: viewBook(r.book) }
}

function writable(request: Request, bookId: unknown): { book: Book } | { error: Response } {
  const blocked = guardWrite(request)
  if (blocked) return { error: blocked }
  const r = guardBook(String(bookId), true)
  return 'error' in r ? r : { book: viewBook(r.book) }
}

const join = (request: Request) => ({ join: request.headers.get('X-Change-Set') })

function refused(res: Exclude<RuleResult<unknown>, { ok: unknown }>): Response {
  if ('invalid' in res) return apiError('invalid_request', { fields: res.invalid })
  return apiError('rule_violation', { rule: res.rule })
}

function findExpense(book: Book, id: unknown): Expense | undefined {
  const e = db.expenses.find((x) => x.id === id && x.book_id === book.id)
  return e && canSee(e, book.me) ? e : undefined
}

function stored(fields: ExpenseFields): Partial<Expense> {
  return Object.fromEntries(EXPENSE_FIELDS.map((k) => [k, fields[k]])) as Partial<Expense>
}

/** GET /expenses filters (api.md): date, category, member_id, item_id, tax_refund. */
function matches(e: Expense, q: URLSearchParams, everyone: string[]): boolean {
  const date = q.get('date')
  const category = q.get('category')
  const member = q.get('member_id')
  const item = q.get('item_id')
  const tr = q.get('tax_refund')
  if (date && e.date !== date) return false
  if (category && e.category !== category) return false
  if (member && !involves(e, member, everyone)) return false
  if (item && e.item_id !== item) return false
  if (tr === 'any' && !e.tax_refund) return false
  if (tr && tr !== 'any' && e.tax_refund?.status !== tr) return false
  return true
}

const newestFirst = (a: Expense, b: Expense) =>
  a.date === b.date ? b.created_at.localeCompare(a.created_at) : b.date.localeCompare(a.date)

const expenseHandlers = [
  http.get(api('/books/:bookId/expenses'), async ({ params, request }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const q = new URL(request.url).searchParams
    const everyone = bookMembers(r.book.id)
      .filter((m) => m.status === 'active')
      .map((m) => m.id)
    const all = bookExpenses(r.book.id)
      .filter((e) => canSee(e, r.book.me) && matches(e, q, everyone))
      .sort(newestFirst)
    return paginate(
      request,
      all.map((e) => viewExpense(e, r.book)),
      (e) => e.id,
    )
  }),

  http.get(api('/books/:bookId/expenses.csv'), async ({ params }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const csv = expensesCsv(r.book, bookMembers(r.book.id))
    return new HttpResponse(csv, {
      headers: {
        'Content-Type': 'text/csv; charset=utf-8',
        'Content-Disposition': 'attachment; filename="expenses.csv"',
      },
    })
  }),

  http.get(api('/books/:bookId/expenses/:expenseId'), async ({ params }) => {
    const r = await readable(params.bookId)
    if ('error' in r) return r.error
    const e = findExpense(r.book, params.expenseId)
    return e ? HttpResponse.json(viewExpense(e, r.book)) : apiError('not_found')
  }),

  http.post(api('/books/:bookId/expenses'), ({ params, request }) =>
    idempotent(request, () => createExpense(params.bookId, request)),
  ),

  http.patch(api('/books/:bookId/expenses/:expenseId'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const e = findExpense(r.book, params.expenseId)
    if (!e) return apiError('not_found')
    const conflict = guardVersion(request, viewExpense(e, r.book), true)
    if (conflict) return conflict
    const members = bookMembers(r.book.id)
    const res = validateExpense(mergeExpense(e, await readBody(request)), r.book, members)
    if (!('ok' in res)) return refused(res)
    // Like the server: a saved expense stays personal or shared.
    if ((res.ok.split.mode === 'personal') !== (e.split.mode === 'personal'))
      return apiError('rule_violation', { rule: 'expense_visibility_fixed' })
    const next = bumped(e, stored(res.ok), r.book.me)
    const cs = commit(
      r.book.id,
      [{ collection: 'expenses', id: e.id, action: 'update', before: e, after: next }],
      join(request),
    )
    return written(viewExpense(next, r.book), cs)
  }),

  http.delete(api('/books/:bookId/expenses/:expenseId'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const e = findExpense(r.book, params.expenseId)
    if (!e) return apiError('not_found')
    const conflict = guardVersion(request, viewExpense(e, r.book), true)
    if (conflict) return conflict
    moveToTrash('expenses', e, r.book.me)
    const cs = commit(
      r.book.id,
      [{ collection: 'expenses', id: e.id, action: 'delete', before: e, after: null }],
      join(request),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]

const summaryHandlers = [
  http.get(api('/books/:bookId/balances'), async ({ params }) => {
    const r = await readable(params.bookId)
    return 'error' in r ? r.error : HttpResponse.json(balanceSummary(r.book))
  }),
  http.get(api('/books/:bookId/settlement'), async ({ params }) => {
    const r = await readable(params.bookId)
    return 'error' in r ? r.error : HttpResponse.json(settlement(r.book))
  }),
  http.get(api('/books/:bookId/rates'), async ({ params }) => {
    const r = await readable(params.bookId)
    return 'error' in r ? r.error : HttpResponse.json(rateTable(r.book))
  }),
  http.get(api('/books/:bookId/budget'), async ({ params }) => {
    const r = await readable(params.bookId)
    return 'error' in r ? r.error : HttpResponse.json(budget(r.book))
  }),
  http.get(api('/books/:bookId/tax-refunds'), async ({ params }) => {
    const r = await readable(params.bookId)
    return 'error' in r ? r.error : HttpResponse.json(taxRefundOverview(r.book))
  }),
]

function findTransfer(book: Book, id: unknown): StoredTransfer | undefined {
  return db.transfers.find((t) => t.id === id && t.book_id === book.id)
}

/**
 * The payer themself, or anyone when the payer is a name nobody has claimed
 * (PM decision 2026-12-19) or someone who has left (PM decision 2026-12-20:
 * treated like an unclaimed name; the backend still answers 404 for a payer
 * or recipient who is not active).
 */
function mayMarkFor(book: Book, payer: string): boolean {
  const m = bookMembers(book.id).find((x) => x.id === payer)
  return payer === book.me || (m !== undefined && (!m.claimed || m.status !== 'active'))
}

/** Nobody can confirm for this recipient, so a mark is the whole thing: unclaimed, or left. */
const confirmsAlone = (m: { claimed: boolean; status: string }) => !m.claimed || m.status !== 'active'

const transferHandlers = [
  // 标为已转: the payer, or anyone on behalf of an unclaimed payer. To an unclaimed name: confirmed in one step (§6.4).
  http.post(api('/books/:bookId/transfers'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const body = await readBody(request)
    const members = bookMembers(r.book.id)
    const to = members.find((m) => m.id === body.to_member_id)
    const from = members.find((m) => m.id === body.from_member_id)
    if (!from || !to || to.id === body.from_member_id || !isMoney(body.amount))
      return apiError('invalid_request', { fields: ['from_member_id', 'to_member_id', 'amount'] })
    if (body.amount.currency !== r.book.settle_currency) return apiError('invalid_request', { fields: ['amount'] })
    // The payer marks it; for a name nobody has claimed, anyone may mark it on their behalf.
    if (!mayMarkFor(r.book, from.id)) return apiError('forbidden')
    const now = new Date().toISOString()
    const t: StoredTransfer = {
      id: newId(),
      book_id: r.book.id,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: r.book.me,
      from_member_id: from.id,
      to_member_id: to.id,
      amount: body.amount,
      status: confirmsAlone(to) ? 'confirmed' : 'sent',
    }
    const cs = commit(
      r.book.id,
      [{ collection: 'transfers', id: t.id, action: 'create', before: null, after: t }],
      join(request),
    )
    return written(viewTransfer(t), cs, 201)
  }),

  // 确认收到: only the recipient, with If-Match.
  http.post(api('/books/:bookId/transfers/:transferId/confirm'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const t = findTransfer(r.book, params.transferId)
    if (!t) return apiError('not_found')
    if (t.to_member_id !== r.book.me) return apiError('forbidden')
    const conflict = guardVersion(request, t, true)
    if (conflict) return conflict
    if (t.status !== 'sent') return apiError('rule_violation', { rule: 'not_sent' })
    const next = bumped(t, { status: 'confirmed' as const }, r.book.me)
    const cs = commit(
      r.book.id,
      [{ collection: 'transfers', id: t.id, action: 'update', before: t, after: next }],
      join(request),
    )
    return written(viewTransfer(next), cs)
  }),

  // Take back a 已转 nobody has confirmed: the payer or whoever marked it (PM decision 2026-12-20).
  // The backend still allows the payer only, so a marker who is not the payer gets 403 there.
  http.delete(api('/books/:bookId/transfers/:transferId'), ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const t = findTransfer(r.book, params.transferId)
    if (!t) return apiError('not_found')
    if (t.from_member_id !== r.book.me && t.updated_by_member_id !== r.book.me) return apiError('forbidden')
    const conflict = guardVersion(request, t, true)
    if (conflict) return conflict
    if (t.status !== 'sent') return apiError('rule_violation', { rule: 'already_confirmed' })
    const cs = commit(
      r.book.id,
      [{ collection: 'transfers', id: t.id, action: 'delete', before: t, after: null }],
      join(request),
    )
    return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
  }),
]

const CURRENCY = /^[A-Z]{3}$/
const RATE = /^\d{1,9}(\.\d{1,10})?$/

const rateHandlers = [
  http.put(api('/books/:bookId/rates/:currency'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const currency = String(params.currency)
    const body = await readBody(request)
    const rate = typeof body.rate === 'string' ? body.rate.trim() : ''
    if (!CURRENCY.test(currency) || currency === r.book.settle_currency)
      return apiError('invalid_request', { fields: ['currency'] })
    if (!RATE.test(rate) || !isPositiveDecimal(rate)) return apiError('invalid_request', { fields: ['rate'] })
    const old = db.rates.find((x) => x.book_id === r.book.id && x.currency === currency)
    // Like the backend today: an existing rate needs If-Match (400 without, also when two agree it at
    // once; PM asked for 409 there, not done yet); If-Match on a rate that does not exist is a 404.
    if (old) {
      const conflict = guardVersion(request, old, true)
      if (conflict) return conflict
    } else if (request.headers.get('If-Match')) return apiError('not_found')
    const now = new Date().toISOString()
    const next: StoredRate = old
      ? bumped(old, { rate }, r.book.me)
      : {
          id: newId(),
          book_id: r.book.id,
          version: 1,
          created_at: now,
          updated_at: now,
          updated_by_member_id: r.book.me,
          currency,
          rate,
        }
    const cs = commit(
      r.book.id,
      [{ collection: 'rates', id: next.id, action: old ? 'update' : 'create', before: old ?? null, after: next }],
      join(request),
    )
    const { version, updated_at, updated_by_member_id } = next
    return written({ currency, rate, version, updated_at, updated_by_member_id }, cs, old ? 200 : 201)
  }),
]

/** Milestone 2: 账本 (api.md). Personal expenses are visible to their payer only. */
/** POST /books/{id}/expenses (behind `idempotent`, like the backend). */
async function createExpense(bookId: unknown, request: Request): Promise<Response> {
  const r = writable(request, bookId)
  if ('error' in r) return r.error
  const body = await readBody(request)
  if (!isMoney(body.amount)) return apiError('invalid_request', { fields: ['amount'] })
  const members = bookMembers(r.book.id)
  const res = validateExpense(mergeExpense(newExpenseDefaults(r.book, members, body.amount), body), r.book, members)
  if (!('ok' in res)) return refused(res)
  const now = new Date().toISOString()
  const e: Expense = {
    id: newId(),
    book_id: r.book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: r.book.me,
    ...res.ok,
    effective: null,
    attachment_ids: [],
  }
  const cs = commit(
    r.book.id,
    [{ collection: 'expenses', id: e.id, action: 'create', before: null, after: e }],
    join(request),
  )
  return written(viewExpense(e, r.book), cs, 201)
}

export const ledgerHandlers = [...expenseHandlers, ...summaryHandlers, ...transferHandlers, ...rateHandlers]
