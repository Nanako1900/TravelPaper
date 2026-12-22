import { HttpResponse, http } from 'msw'
import type { Book, Expense, Money } from '@/api/types'
import { isPositiveDecimal } from '@/features/ledger/engine'
import { bookMembers, bumped, commit, db, findBook, moveToTrash, viewBook } from '../db'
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
  ifMatch,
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
  balancesOf,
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

/** No account here any more, or never had one: someone else may act for them (backend `payments.claimed`). */
const away = (m: { claimed: boolean; status: string }) => !m.claimed || m.status !== 'active'

/** The payer themself, or anyone when the payer has no account, left or was removed (openapi markTransferSent). */
function mayMarkFor(book: Book, payer: string): boolean {
  const m = bookMembers(book.id).find((x) => x.id === payer)
  return payer === book.me || (m !== undefined && away(m))
}

/**
 * Who may take a mark back (backend `payments.cancelStatus`): a one-step confirmation only its marker;
 * an unconfirmed 已转 the marker, the payer, or anyone active once the payer left or was removed.
 * Answers the status the transfer must have, or null for 403.
 */
function cancelStatus(book: Book, t: StoredTransfer): StoredTransfer['status'] | null {
  const mark = db.transferMarks.get(t.id)
  const marker = (mark?.marker ?? t.updated_by_member_id) === book.me
  if (mark?.oneStep) return marker ? 'confirmed' : null
  const payer = bookMembers(book.id).find((m) => m.id === t.from_member_id)
  const payerGone = payer !== undefined && payer.status !== 'active' && t.status === 'sent'
  return marker || t.from_member_id === book.me || payerGone ? 'sent' : null
}

/**
 * A payer who left (not one who was removed) may still take back their own mark nobody has confirmed,
 * by id and current version; for them everything else, including every refusal, is 404 (openapi cancelTransfer).
 */
function departedWithdrawal(request: Request, bookId: unknown, transferId: unknown): Response {
  const blocked = guardWrite(request)
  if (blocked) return blocked
  const book = findBook(String(bookId))
  const me = book && db.members.find((m) => m.id === book.me)
  const t = book && db.transfers.find((x) => x.id === transferId && x.book_id === book.id)
  const ok =
    book &&
    !book.deleted_at &&
    !book.archived &&
    me?.status === 'left' &&
    t &&
    t.status === 'sent' &&
    t.from_member_id === me.id &&
    db.transferMarks.get(t.id)?.marker === me.id &&
    ifMatch(request) === t.version
  if (!ok) return apiError('not_found')
  const cs = commit(book.id, [{ collection: 'transfers', id: t.id, action: 'delete', before: t, after: null }])
  return new HttpResponse(null, { status: 204, headers: { 'X-Change-Set': cs } })
}

/** The payer's unconfirmed 已转 to this recipient: the one of this amount, and the first of any amount (by id). */
function inFlight(book: Book, from: string, to: string, amount: Money) {
  const sent = db.transfers
    .filter((t) => t.book_id === book.id && t.status === 'sent' && t.from_member_id === from && t.to_member_id === to)
    .sort((a, b) => a.id.localeCompare(b.id))
  return { first: sent[0], match: sent.find((t) => t.amount.amount === amount.amount) }
}

function createTransfer(
  book: Book,
  request: Request,
  from: string,
  to: string,
  amount: Money,
  status: 'sent' | 'confirmed',
): Response {
  const now = new Date().toISOString()
  const t: StoredTransfer = {
    id: newId(),
    book_id: book.id,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: book.me,
    from_member_id: from,
    to_member_id: to,
    amount,
    status,
  }
  db.transferMarks.set(t.id, { marker: book.me, oneStep: status === 'confirmed' })
  const cs = commit(
    book.id,
    [{ collection: 'transfers', id: t.id, action: 'create', before: null, after: t }],
    join(request),
  )
  return written(viewTransfer(t), cs, 201)
}

function confirmTransfer(book: Book, request: Request, t: StoredTransfer): Response {
  const next = bumped(t, { status: 'confirmed' as const }, book.me)
  const cs = commit(
    book.id,
    [{ collection: 'transfers', id: t.id, action: 'update', before: t, after: next }],
    join(request),
  )
  return written(viewTransfer(next), cs)
}

/**
 * openapi recordTransferReceived: confirms the payer's 已转 of this amount; another amount in flight is
 * `transfer_already_sent`; with none, a one-step confirmation up to what the payer owes and I am owed.
 */
async function recordReceived(bookId: unknown, request: Request): Promise<Response> {
  const r = writable(request, bookId)
  if ('error' in r) return r.error
  const body = await readBody(request)
  const from = bookMembers(r.book.id).find((m) => m.id === body.from_member_id)
  if (!from || from.id === body.to_member_id || !isMoney(body.amount))
    return apiError('invalid_request', { fields: ['from_member_id', 'to_member_id', 'amount'] })
  if (body.amount.currency !== r.book.settle_currency) return apiError('invalid_request', { fields: ['amount'] })
  if (body.to_member_id !== r.book.me) return apiError('forbidden')
  const { first, match } = inFlight(r.book, from.id, r.book.me, body.amount)
  if (match) return confirmTransfer(r.book, request, match)
  if (first) return apiError('transfer_already_sent', { current: viewTransfer(first) })
  const net = (id: string) => balancesOf(r.book).find((b) => b.member_id === id)?.net ?? 0
  if (body.amount.amount > Math.min(-net(from.id), net(r.book.me)))
    return apiError('rule_violation', { rule: 'receipt_exceeds_balance' })
  return createTransfer(r.book, request, from.id, r.book.me, body.amount, 'confirmed')
}

const transferHandlers = [
  // 标为已转: the payer, or anyone for a payer with no account or gone. To such a recipient: confirmed in one
  // step, web only (§6.4, openapi 0.7.0).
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
    if (!mayMarkFor(r.book, from.id)) return apiError('forbidden')
    const { match } = inFlight(r.book, from.id, to.id, body.amount)
    if (match) return apiError('transfer_already_sent', { current: viewTransfer(match) })
    return createTransfer(r.book, request, from.id, to.id, body.amount, away(to) ? 'confirmed' : 'sent')
  }),

  // 已收到, by the recipient only: needs an Idempotency-Key, refuses If-Match.
  http.post(api('/books/:bookId/transfers/received'), ({ params, request }) => {
    if (!request.headers.get('Idempotency-Key')) return apiError('invalid_request', { fields: ['Idempotency-Key'] })
    if (request.headers.get('If-Match')) return apiError('invalid_request', { fields: ['If-Match'] })
    return idempotent(request, () => recordReceived(params.bookId, request))
  }),

  // 确认收到, with If-Match: the recipient; anyone when the recipient has no account any more or is gone.
  http.post(api('/books/:bookId/transfers/:transferId/confirm'), async ({ params, request }) => {
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const t = findTransfer(r.book, params.transferId)
    if (!t) return apiError('not_found')
    const to = bookMembers(r.book.id).find((m) => m.id === t.to_member_id)
    if (t.to_member_id !== r.book.me && !(to && away(to))) return apiError('forbidden')
    const conflict = guardVersion(request, t, true)
    if (conflict) return conflict
    if (t.status !== 'sent') return apiError('rule_violation', { rule: 'not_sent' })
    return confirmTransfer(r.book, request, t)
  }),

  // Take a mark back (see cancelStatus); a payer who left goes through departedWithdrawal.
  http.delete(api('/books/:bookId/transfers/:transferId'), ({ params, request }) => {
    const book = findBook(String(params.bookId))
    if (book && db.members.find((m) => m.id === book.me)?.status === 'left')
      return departedWithdrawal(request, params.bookId, params.transferId)
    const r = writable(request, params.bookId)
    if ('error' in r) return r.error
    const t = findTransfer(r.book, params.transferId)
    if (!t) return apiError('not_found')
    const status = cancelStatus(r.book, t)
    if (!status) return apiError('forbidden')
    const conflict = guardVersion(request, t, true)
    if (conflict) return conflict
    if (t.status !== status) return apiError('rule_violation', { rule: 'already_confirmed' })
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
    // openapi IfMatchExistingRate (0.7.0): on an existing rate, no If-Match (two people agreeing it at once)
    // or an old one is 409 version_conflict with `current`; If-Match on a rate that does not exist is a 404.
    if (old) {
      const v = ifMatch(request)
      if (v === null && request.headers.get('If-Match')) return apiError('invalid_request', { fields: ['If-Match'] })
      if (v !== old.version) {
        const { currency: c, rate: cur, version, updated_at, updated_by_member_id } = old
        return apiError('version_conflict', {
          current: { currency: c, rate: cur, version, updated_at, updated_by_member_id },
        })
      }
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
