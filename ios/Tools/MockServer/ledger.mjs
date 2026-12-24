// 账本里给界面测试摆场景用的两样。记收款、收款提醒、`refund_summary` 网页的假数据自己有（契约 0.13），不在这里。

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

/**
 * 界面测试用：阿树在他自己的手机上标了一笔已转给小禾（一次只有一个人登录着，所以不经过登录）。
 * `from`、`to` 换成别人（me 阿树、he 小禾、tuan 团团，没登录过）。
 */
export function markSent(m, { amount, from = 'me', to = 'he' }) {
  const { bookId, members } = m.SAMPLE
  const t = transfer(m, bookId, members[from], members[to], { amount, currency: 'CNY' }, 'sent', members[from])
  m.db.transferMarks.set(t.id, { marker: members[from], oneStep: false })
  m.commit(bookId, [{ collection: 'transfers', id: t.id, action: 'create', before: null, after: t }])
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
