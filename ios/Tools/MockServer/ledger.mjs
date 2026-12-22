// 账本里网页的假数据还没有的几样，照契约补上（docs/contract/api.md「账本」、data-model.md「转账」）：
// - 收款人直接记收款：POST /books/{id}/transfers/received
// - 付款人看到的 `transfer_received` 提醒
// - `refund_summary`：在路上、没到门槛、缺汇率、不知道门槛，共同的和我的分开算
// 只用网页假数据里现成的零件和记账引擎，不另编字段和错误码。网页自己有了这几样以后，这里删掉。

const WEEK = 7 * 24 * 3600 * 1000

/** 422 `transfer_already_sent` 不在网页的错误码里，回答自己拼（openapi MarkTransferError）。 */
const alreadySent = (current) =>
  Response.json(
    { error: { code: 'transfer_already_sent', message: 'transfer already sent', details: { current } } },
    { status: 422 },
  )

/** 收款人本人记收款。带键的重放和网页其他 POST 走同一个 `idempotent`。 */
export function receive(m, request, bookId) {
  const key = request.headers.get('Idempotency-Key')
  if (!key) return m.apiError('invalid_request', { fields: ['Idempotency-Key'] })
  if (request.headers.has('If-Match')) return m.apiError('invalid_request', { fields: ['If-Match'] })
  return m.idempotent(request, () => record(m, request, bookId))
}

async function record(m, request, bookId) {
  const blocked = m.guardWrite(request)
  if (blocked) return blocked
  const r = m.guardBook(bookId, true)
  if ('error' in r) return r.error
  const book = m.viewBook(r.book)
  const { from_member_id: from, to_member_id: to, amount, ...rest } = await m.readBody(request)
  if (Object.keys(rest).length || from === to || !(Number.isInteger(amount?.amount) && amount.amount > 0) || amount.currency !== book.settle_currency)
    return m.apiError('invalid_request', { fields: ['amount'] })
  const members = m.bookMembers(book.id)
  if (!members.some((x) => x.id === from) || !members.some((x) => x.id === to)) return m.apiError('not_found')
  if (to !== book.me) return m.apiError('forbidden')

  const join = { join: request.headers.get('X-Change-Set') }
  const waiting = m
    .bookTransfers(book.id)
    .filter((t) => t.status === 'sent' && t.from_member_id === from && t.to_member_id === to)
    .sort((a, b) => a.id.localeCompare(b.id))
  const same = waiting.find((t) => t.amount.amount === amount.amount)
  if (same) {
    const next = m.bumped(same, { status: 'confirmed' }, book.me)
    const ops = [{ collection: 'transfers', id: same.id, action: 'update', before: same, after: next }]
    return m.written(m.viewTransfer(next), m.commit(book.id, ops, join))
  }
  if (waiting.length) return alreadySent(m.viewTransfer(waiting[0]))

  const net = (id) => m.balanceSummary(book).balances.find((b) => b.member_id === id)?.net.amount ?? 0
  if (amount.amount > Math.min(-net(from), net(to))) return m.apiError('rule_violation', { rule: 'receipt_exceeds_balance' })
  const made = transfer(m, book.id, from, to, amount, 'confirmed', book.me)
  m.db.transferMarks.set(made.id, { marker: book.me, oneStep: true })
  const ops = [{ collection: 'transfers', id: made.id, action: 'create', before: null, after: made }]
  return m.written(m.viewTransfer(made), m.commit(book.id, ops, join), 201)
}

function transfer(m, bookId, from, to, amount, status, by) {
  const now = new Date().toISOString()
  return {
    id: m.newId(),
    book_id: bookId,
    version: 1,
    created_at: now,
    updated_at: now,
    updated_by_member_id: by,
    from_member_id: from,
    to_member_id: to,
    amount,
    status,
  }
}

/** 界面测试用：阿树在他自己的手机上标了一笔已转给小禾（一次只有一个人登录着，所以不经过登录）。 */
export function markSent(m, amount) {
  const { bookId, members } = m.SAMPLE
  const t = transfer(m, bookId, members.me, members.he, { amount, currency: 'CNY' }, 'sent', members.me)
  m.db.transferMarks.set(t.id, { marker: members.me, oneStep: false })
  m.commit(bookId, [{ collection: 'transfers', id: t.id, action: 'create', before: null, after: t }])
}

/** 收款人本人确认过、7 天以内的转账，提醒付款人（撤回了就没有了）。 */
export function withReceived(m, url, page) {
  if (url.searchParams.get('cursor')) return page
  const only = url.searchParams.get('book_id')
  const mine = new Map(m.db.books.filter((b) => !b.deleted_at && !b.archived && (!only || b.id === only)).map((b) => [b.id, b.me]))
  const received = m.db.transfers.filter(
    (t) =>
      t.status === 'confirmed' &&
      mine.get(t.book_id) === t.from_member_id &&
      t.updated_by_member_id === t.to_member_id &&
      Date.now() - new Date(t.updated_at).getTime() < WEEK,
  )
  const items = received.map((t) => ({
    kind: 'transfer_received',
    target: { book_id: t.book_id, type: 'transfer', id: t.id },
    subject: null,
    date: null,
    actor_member_id: t.to_member_id,
  }))
  return { ...page, items: [...page.items, ...items] }
}

const zero = () => ({ in_transit: 0, below_threshold: 0, missing_rate_count: 0, unknown_threshold_count: 0 })

/** 同一本护照、同一家店、同一天（没退成的不算）：去税合计够不够门槛。只有日元有规则。 */
function meets(m, e, among) {
  const tr = e.tax_refund
  const total = among
    .map((o) => o.tax_refund)
    .filter(
      (o) =>
        o.status !== 'failed' &&
        o.passport_member_id === tr.passport_member_id &&
        o.store === tr.store &&
        o.purchase_date === tr.purchase_date &&
        o.tax_included.currency === tr.tax_included.currency,
    )
    .reduce((n, o) => n + (m.taxExcluded(o.tax_included, o.tax_rate)?.amount ?? 0), 0)
  return total >= m.JP_RULES.threshold
}

/** 照后端 refund_summary.go：共同的只用共同的购买判断门槛，我的用我看得到的全部购买判断。 */
export function refundSummary(m, book) {
  const cur = book.settle_currency
  const members = m.bookMembers(book.id)
  const seen = m.bookExpenses(book.id).filter((e) => e.tax_refund && m.canSee(e, book.me))
  const isPersonal = (e) => e.split.mode === 'personal'
  const shared = zero(), mine = zero(), payers = new Map()
  let visible = 0
  for (const e of seen) {
    const status = e.tax_refund.status
    if (status !== 'pending_customs' && status !== 'customs_confirmed') continue
    const pending = status === 'pending_customs'
    const known = !pending || e.tax_refund.tax_included.currency === m.JP_RULES.thresholdCurrency
    const amount = known ? m.pendingRefundOf(e, cur, m.ratesOf(book.id)) : null
    if (!amount) {
      const gap = known ? 'missing_rate_count' : 'unknown_threshold_count'
      if (!isPersonal(e)) shared[gap] += 1
      if (isPersonal(e) || e.payers.some((p) => p.member_id === book.me)) mine[gap] += 1
      continue
    }
    const forMe = !pending || meets(m, e, seen) ? 'in_transit' : 'below_threshold'
    if (forMe === 'in_transit') visible += amount.amount
    if (isPersonal(e)) {
      mine[forMe] += amount.amount
      continue
    }
    const forAll = !pending || meets(m, e, seen.filter((o) => !isPersonal(o))) ? 'in_transit' : 'below_threshold'
    shared[forAll] += amount.amount
    for (const [id, n] of m.paidShares(e, amount.amount, members)) {
      if (forAll === 'in_transit') payers.set(id, (payers.get(id) ?? 0) + n)
      if (id === book.me) mine[forMe] += n
    }
  }
  const money = (amount) => ({ amount, currency: cur })
  const render = (a) => ({ ...a, in_transit: money(a.in_transit), below_threshold: money(a.below_threshold) })
  return { summary: { shared: render(shared), mine: render(mine) }, payers, visible }
}

/** 场景 `refundGaps`：两笔韩元的退税，一笔海关确认过（缺汇率），一笔待出境（没有韩元的门槛规则）。 */
export function addRefundGaps(m) {
  const { db, SAMPLE } = m
  const from = db.expenses.find((e) => e.book_id === SAMPLE.bookId && e.tax_refund?.status === 'pending_customs' && e.split.mode !== 'personal')
  const won = (amount) => ({ amount, currency: 'KRW' })
  const add = (description, status) =>
    db.expenses.push({
      ...from,
      id: m.newId(),
      description,
      amount: won(55000),
      payers: [{ member_id: SAMPLE.members.me, amount: 55000 }],
      tax_refund: { ...from.tax_refund, status, store: '示例免税店', tax_included: won(55000), estimated_refund: won(5000) },
    })
  add('示例免税店的茶杯', 'customs_confirmed')
  add('示例免税店的手帕', 'pending_customs')
}
