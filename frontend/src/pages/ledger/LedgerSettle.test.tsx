import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Expense } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import type { StoredTransfer } from '@/mocks/fixtures/sampleLedger'
import { seedDepartures } from '@/mocks/fixtures/departures'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { expectNet, viewAsHe } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
const { me, he, tuan } = SAMPLE.members

const settleSection = () => screen.getByRole('region', { name: '怎么结清' })

function sentTransfer(patch: Partial<StoredTransfer> = {}): StoredTransfer {
  const at = new Date().toISOString()
  const t: StoredTransfer = {
    id: 'transfer-1',
    book_id: SAMPLE.bookId,
    version: 1,
    created_at: at,
    updated_at: at,
    updated_by_member_id: me,
    from_member_id: me,
    to_member_id: he,
    amount: { amount: 114202, currency: 'CNY' },
    status: 'sent',
    ...patch,
  }
  db.transfers.push(t)
  return t
}

describe('怎么结清', () => {
  it('suggests the fewest transfers; only the payer can mark one, and it can be undone', async () => {
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).getAllByRole('button', { name: '标为已转' })).toHaveLength(1)

    await user.click(within(section).getByRole('button', { name: '标为已转' }))
    expect(await within(section).findByText('已转，等小禾确认收到')).toBeInTheDocument()
    expect(screen.getByText('已标为已转')).toBeInTheDocument()
    expect(db.transfers[0]).toMatchObject({ from_member_id: me, to_member_id: he, status: 'sent' })
    // Not counted until 小禾 confirms; not suggested twice either.
    await expectNet('阿树（你）', '-CN¥1,142.02')
    expect(within(settleSection()).queryByRole('button', { name: '标为已转' })).not.toBeInTheDocument()
    expect(within(settleSection()).queryByRole('button', { name: '确认收到' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await within(settleSection()).findByRole('button', { name: '标为已转' })).toBeInTheDocument()
    expect(db.transfers).toHaveLength(0)
  })

  it('lets the payer take back a 已转 nobody has confirmed', async () => {
    sentTransfer()
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    await user.click(within(section).getByRole('button', { name: '撤回已转' }))
    expect(await screen.findByText('已撤回已转')).toBeInTheDocument()
    await waitFor(() => expect(db.transfers).toHaveLength(0))
    expect(await within(settleSection()).findByRole('button', { name: '标为已转' })).toBeInTheDocument()
  })

  it('only the recipient confirms, and then it counts', async () => {
    sentTransfer()
    viewAsHe()
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).queryByRole('button', { name: '撤回已转' })).not.toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '确认收到' }))
    expect(await within(settleSection()).findByText('已收到', { selector: 'span' })).toBeInTheDocument()
    expect(screen.getByText('已确认收到')).toBeInTheDocument()
    // The server never reverts a confirmation, so the toast offers no 撤回.
    expect(
      within(screen.getByText('已确认收到').closest('[role=status]') as HTMLElement).queryByRole('button', {
        name: '撤回',
      }),
    ).not.toBeInTheDocument()
    expect(db.transfers[0]?.status).toBe('confirmed')
    await expectNet('阿树', '两清')
    await expectNet('小禾（你）', '+CN¥800.56')
  })

  it('anyone may mark a transfer for a payer nobody has claimed; the recipient still confirms it', async () => {
    const { user, unmount } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).getByText('团团还没登录。团团转了的话，你可以替TA标。')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '替团团标为已转' }))
    expect(await screen.findByText('已替团团标为已转')).toBeInTheDocument()
    expect(db.transfers[0]).toMatchObject({ from_member_id: tuan, to_member_id: he, status: 'sent' })
    expect(await within(settleSection()).findByText('已转，等小禾确认收到')).toBeInTheDocument()
    expect(within(settleSection()).getByRole('button', { name: '撤回已转' })).toBeInTheDocument()
    expect(within(settleSection()).queryByRole('button', { name: '确认收到' })).not.toBeInTheDocument()
    unmount()

    viewAsHe()
    const again = renderApp(path)
    const mine = await screen.findByRole('region', { name: '怎么结清' })
    await again.user.click(within(mine).getByRole('button', { name: '确认收到' }))
    expect(await within(settleSection()).findByText('已收到', { selector: 'span' })).toBeInTheDocument()
    await expectNet('团团', '两清')
  })

  it('when the unclaimed payer pays me, marking it sent and confirming receipt are two separate steps', async () => {
    const lunch = db.expenses.find((e) => e.id === SAMPLE_LEDGER.expenses.lunch) as Expense
    db.expenses = [
      {
        ...lunch,
        amount: { amount: 4000, currency: 'JPY' },
        payers: [{ member_id: me, amount: 4000 }],
        split: { mode: 'subset', parts: [{ member_id: tuan }] },
      },
    ]
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    await user.click(within(section).getByRole('button', { name: '替团团标为已转' }))
    expect(await within(settleSection()).findByRole('button', { name: '确认收到' })).toBeInTheDocument()
    expect(db.transfers[0]?.status).toBe('sent')
    await expectNet('阿树（你）', '+CN¥194.00')
    await user.click(within(settleSection()).getByRole('button', { name: '确认收到' }))
    expect(await screen.findByText('大家的账都清了。之后再记账，账本会重新打开。')).toBeInTheDocument()
    expect(db.transfers[0]?.status).toBe('confirmed')
  })

  it('the server refuses a confirm from anyone but the recipient, and a mark for a claimed payer by someone else', async () => {
    sentTransfer()
    const { request } = await import('@/api/client')
    await expect(
      request(`/books/${SAMPLE.bookId}/transfers/transfer-1/confirm`, { method: 'POST', ifMatch: 1 }),
    ).rejects.toMatchObject({ code: 'forbidden' })
    await expect(
      request(`/books/${SAMPLE.bookId}/transfers`, {
        method: 'POST',
        body: { from_member_id: he, to_member_id: tuan, amount: { amount: 100, currency: 'CNY' } },
      }),
    ).rejects.toMatchObject({ code: 'forbidden' })
    // On behalf of an unclaimed payer, anyone may mark it.
    const ok = await request<{ status: string }>(`/books/${SAMPLE.bookId}/transfers`, {
      method: 'POST',
      body: { from_member_id: tuan, to_member_id: he, amount: { amount: 100, currency: 'CNY' } },
    })
    expect(ok.data.status).toBe('sent')
  })

  it('settles in one step when the recipient is a name nobody has claimed yet', async () => {
    // Only 团团 paid, and only for me: I owe 团团 CN¥194.00.
    const lunch = db.expenses.find((e) => e.id === SAMPLE_LEDGER.expenses.lunch) as Expense
    db.expenses = [
      {
        ...lunch,
        amount: { amount: 4000, currency: 'JPY' },
        payers: [{ member_id: tuan, amount: 4000 }],
        split: { mode: 'subset', parts: [{ member_id: me }] },
      },
    ]
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).getByText('团团还没登录，标为已转就算结清。')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '标为已转' }))
    expect(await screen.findByText('已标为已转，这笔结清了')).toBeInTheDocument()
    expect(db.transfers[0]?.status).toBe('confirmed')
    expect(await screen.findByText('大家的账都清了。之后再记账，账本会重新打开。')).toBeInTheDocument()
  })

  it('lets whoever marked it take back a 已转 for someone else, but not a bystander', async () => {
    sentTransfer({ from_member_id: tuan, to_member_id: he, updated_by_member_id: me })
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    await user.click(within(section).getByRole('button', { name: '撤回已转' }))
    expect(await screen.findByText('已撤回已转')).toBeInTheDocument()
    await waitFor(() => expect(db.transfers).toHaveLength(0))
  })

  it('shows no 撤回已转 to someone who neither paid nor marked it', async () => {
    sentTransfer({ from_member_id: tuan, to_member_id: me, updated_by_member_id: he })
    renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(await within(section).findByRole('button', { name: '确认收到' })).toBeInTheDocument()
    expect(within(section).queryByRole('button', { name: '撤回已转' })).not.toBeInTheDocument()
  })

  it('says in words who may take it back when the server refuses', async () => {
    sentTransfer({ from_member_id: tuan, to_member_id: he, updated_by_member_id: me })
    server.use(
      http.delete('*/api/v1/books/:bookId/transfers/:transferId', () =>
        HttpResponse.json({ error: { code: 'forbidden', message: 'forbidden', details: {} } }, { status: 403 }),
      ),
    )
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    await user.click(within(section).getByRole('button', { name: '撤回已转' }))
    expect(
      await screen.findByText('只有付款人、标记的人能撤回这笔已转；付款人离开后，书里的人也可以。'),
    ).toBeInTheDocument()
  })

  it('lets anyone still in the book take back a 已转 whose payer has left (openapi 0.7.0)', async () => {
    sentTransfer({ from_member_id: he, to_member_id: tuan, updated_by_member_id: he })
    const xiaohe = db.members.find((m) => m.id === he)
    if (xiaohe) xiaohe.status = 'left'
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).getByText('小禾已经不在书里了。这笔要是没转成，你可以替TA撤回。')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '替小禾撤回已转' }))
    expect(await screen.findByText('已替小禾撤回已转')).toBeInTheDocument()
    await waitFor(() => expect(db.transfers).toHaveLength(0))
  })

  it('lets anyone still in the book confirm a 已转 to someone who has left', async () => {
    sentTransfer({ from_member_id: tuan, to_member_id: he, updated_by_member_id: me })
    const xiaohe = db.members.find((m) => m.id === he)
    if (xiaohe) xiaohe.status = 'removed'
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(within(section).getByText('小禾已经不在书里了。确实收到了的话，你可以替TA确认。')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '替小禾确认收到' }))
    expect(await screen.findByText('已替小禾确认收到')).toBeInTheDocument()
    await waitFor(() => expect(db.transfers[0]?.status).toBe('confirmed'))
  })

  it('lets whoever marked a one-step confirmation take it back, and nobody else', async () => {
    sentTransfer({ from_member_id: me, to_member_id: tuan, status: 'confirmed' })
    db.transferMarks.set('transfer-1', { marker: me, oneStep: true })
    const { unmount } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(await within(section).findByText('这笔是你标的，标完就算结清。标错了可以撤回。')).toBeInTheDocument()
    unmount()

    viewAsHe()
    renderApp(path)
    const theirs = await screen.findByRole('region', { name: '怎么结清' })
    await within(theirs).findByText('已收到', { selector: 'span' })
    expect(within(theirs).queryByRole('button', { name: '撤回已转' })).not.toBeInTheDocument()
    // The server agrees: only the marker.
    const { request } = await import('@/api/client')
    await expect(
      request(`/books/${SAMPLE.bookId}/transfers/transfer-1`, { method: 'DELETE', ifMatch: 1 }),
    ).rejects.toMatchObject({ code: 'forbidden' })
    expect(db.transfers).toHaveLength(1)
  })

  it('takes back my one-step confirmation', async () => {
    sentTransfer({ from_member_id: me, to_member_id: tuan, status: 'confirmed' })
    db.transferMarks.set('transfer-1', { marker: me, oneStep: true })
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    await user.click(await within(section).findByRole('button', { name: '撤回已转' }))
    expect(await screen.findByText('已撤回已转')).toBeInTheDocument()
    await waitFor(() => expect(db.transfers).toHaveLength(0))
  })

  it('treats someone who left like an unclaimed name: anyone marks for them, and paying them is one step', async () => {
    const lunch = db.expenses.find((e) => e.id === SAMPLE_LEDGER.expenses.lunch) as Expense
    const xiaohe = db.members.find((m) => m.id === he)
    if (xiaohe) xiaohe.status = 'left'
    db.expenses = [
      {
        ...lunch,
        amount: { amount: 4000, currency: 'JPY' },
        payers: [{ member_id: he, amount: 4000 }],
        split: { mode: 'subset', parts: [{ member_id: tuan }] },
      },
    ]
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(await within(section).findByText('小禾已经退出了，标为已转就算结清。')).toBeInTheDocument()
    await user.click(within(section).getByRole('button', { name: '替团团标为已转' }))
    await waitFor(() => expect(db.transfers[0]).toMatchObject({ from_member_id: tuan, to_member_id: he }))
    expect(db.transfers[0]?.status).toBe('confirmed')
  })

  it('never says 已结清 while a shared expense could not be converted', async () => {
    db.expenses = db.expenses.filter((e) => e.id === SAMPLE_LEDGER.expenses.lunch)
    const lunch = db.expenses[0] as Expense
    db.expenses.push({
      ...lunch,
      id: 'no-rate',
      amount: { amount: 1000, currency: 'USD' },
      charged: null,
      payers: [{ member_id: me, amount: 1000 }],
      split: { mode: 'subset', parts: [{ member_id: me }] },
    })
    const at = new Date().toISOString()
    const base = { book_id: SAMPLE.bookId, version: 1, created_at: at, updated_at: at, status: 'confirmed' as const }
    db.transfers = [
      {
        ...base,
        id: 't1',
        updated_by_member_id: he,
        from_member_id: he,
        to_member_id: me,
        amount: { amount: 5335, currency: 'CNY' },
      },
      {
        ...base,
        id: 't2',
        updated_by_member_id: me,
        from_member_id: tuan,
        to_member_id: me,
        amount: { amount: 5335, currency: 'CNY' },
      },
    ]
    renderApp(path)
    expect(await screen.findByText(/有 1 笔换算不了，没算进余额。/)).toBeInTheDocument()
    expect(screen.queryByText('已结清')).not.toBeInTheDocument()
  })

  it("offers each right of the 'departures' mock scenario on its own row", async () => {
    seedDepartures()
    renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    expect(await within(section).findByRole('button', { name: '替小禾撤回已转' })).toBeInTheDocument()
    // 团团's 已转 to 小禾, and mine from before 小禾 left: anyone still here may confirm them.
    expect(within(section).getAllByRole('button', { name: '替小禾确认收到' })).toHaveLength(2)
    // Mine to take back: my 已转 to 小禾, and my one-step payment to 小禾.
    expect(within(section).getAllByRole('button', { name: '撤回已转' })).toHaveLength(2)
    expect(within(section).getByText('这笔是你标的，标完就算结清。标错了可以撤回。')).toBeInTheDocument()
  })

  it('keeps both versions when a 已转 was confirmed meanwhile', async () => {
    const t = sentTransfer()
    const { user } = renderApp(path)
    const section = await screen.findByRole('region', { name: '怎么结清' })
    Object.assign(t, { status: 'confirmed', version: 2, updated_by_member_id: he })
    await user.click(within(section).getByRole('button', { name: '撤回已转' }))
    const alert = await within(section).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('这笔现在是"已收到"')
    await user.click(within(alert).getByRole('button', { name: '用对方的' }))
    await waitFor(() => expect(within(settleSection()).queryByRole('alert')).not.toBeInTheDocument())
  })
})

describe('汇率', () => {
  it('edits the agreed rate with If-Match and recalculates the whole book; undo puts it back', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '改 JPY 的汇率' }))
    const sheet = await screen.findByRole('dialog', { name: 'JPY 的汇率' })
    const input = within(sheet).getByLabelText('1 JPY 折合多少 CNY')
    expect(input).toHaveValue('0.0485')
    await user.clear(input)
    await user.type(input, 'abc')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('写一个大于 0 的数，最多 10 位小数')).toBeInTheDocument()
    await user.clear(input)
    await user.type(input, '0.05')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    expect(screen.getByText('汇率已改，全书重算了')).toBeInTheDocument()
    expect(await screen.findByText('1 JPY = 0.05 CNY')).toBeInTheDocument()
    // Same expenses at 0.05: the sum changes everywhere (my charged 电话卡 stays CN¥152.30).
    await expectNet('小禾', '垫了 CN¥3,352.50 · 该出 CN¥1,348.27应收+CN¥2,004.23')
    expect(db.rates[0]).toMatchObject({ rate: '0.05', version: 2 })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('1 JPY = 0.0485 CNY')).toBeInTheDocument()
    await expectNet('小禾', '+CN¥1,942.58')
  })

  it('shows who changed the rate meanwhile and lets me choose', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '改 JPY 的汇率' }))
    const sheet = await screen.findByRole('dialog', { name: 'JPY 的汇率' })
    Object.assign(db.rates[0] ?? {}, { rate: '0.048', version: 2, updated_by_member_id: he })
    const input = within(sheet).getByLabelText('1 JPY 折合多少 CNY')
    await user.clear(input)
    await user.type(input, '0.049')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('1 JPY = 0.048 CNY')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(db.rates[0]).toMatchObject({ rate: '0.049', version: 3 })
  })
})

describe('汇率 — two people agree a new one at once', () => {
  it('treats the 409 for a rate agreed meanwhile (no If-Match) as a conflict and shows the rate that won', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '加 USD 的汇率' }))
    const sheet = await screen.findByRole('dialog', { name: 'USD 的汇率' })
    const at = new Date().toISOString()
    db.rates.push({
      id: 'rate-usd',
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: at,
      updated_at: at,
      updated_by_member_id: he,
      currency: 'USD',
      rate: '7.1',
    })
    await user.type(within(sheet).getByLabelText('1 USD 折合多少 CNY'), '7.2')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('1 USD = 7.1 CNY')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(db.rates.find((r) => r.currency === 'USD')).toMatchObject({ rate: '7.2', version: 2 })
  })

  it('shows the current rate from the 409 without reading the rates again', async () => {
    server.use(
      http.put('*/api/v1/books/:bookId/rates/:currency', () =>
        HttpResponse.json(
          {
            error: {
              code: 'version_conflict',
              message: 'version conflict',
              details: {
                current: { currency: 'USD', rate: '7.1', version: 1, updated_by_member_id: he, updated_at: '' },
              },
            },
          },
          { status: 409 },
        ),
      ),
    )
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '加 USD 的汇率' }))
    const sheet = await screen.findByRole('dialog', { name: 'USD 的汇率' })
    await user.type(within(sheet).getByLabelText('1 USD 折合多少 CNY'), '7.2')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByRole('alert')).toHaveTextContent('1 USD = 7.1 CNY')
  })
})

describe('预算和实际', () => {
  it('keeps estimates as ranges and links each actual to the expenses behind it', async () => {
    const { user, router } = renderApp(path)
    const section = await screen.findByRole('region', { name: '预算和实际' })
    // 星原山庄 is estimated at JP¥42,000–48,000 → CN¥2,037.00–2,328.00, plus the bus legs.
    expect(within(section).getAllByText('CN¥2,124.30–2,415.30').length).toBeGreaterThan(0)

    await user.click(within(section).getByRole('radio', { name: '按类别' }))
    await user.click(within(section).getByRole('button', { name: '买实际 CN¥1,511.74，看是哪几笔' }))
    expect(router.state.location.search).toBe('?category=shop')
    expect(await screen.findByText('4 笔 · 分摊的合计 CN¥1,511.74')).toBeInTheDocument()
    expect(screen.getByLabelText('类别')).toHaveValue('shop')

    await user.click(within(section).getByRole('radio', { name: '按人' }))
    await user.click(within(section).getByRole('button', { name: '小禾实际 CN¥1,309.34，看是哪几笔' }))
    expect(await screen.findByText(/小禾的份额合计 CN¥1,309.34/)).toBeInTheDocument()
    expect(
      within(screen.getByRole('button', { name: '看「河畔旅舍 2 晚」' })).getByText('小禾的份额 CN¥582.00'),
    ).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '清除筛选' }))
    expect(await screen.findByText('11 笔 · 分摊的合计 CN¥4,690.44')).toBeInTheDocument()
  })

  it('filters 明细 by day, person and tax-refund state', async () => {
    const { user } = renderApp(path)
    await screen.findByText('11 笔 · 分摊的合计 CN¥4,690.44')
    await user.selectOptions(screen.getByLabelText('退税'), 'pending_customs')
    expect(await screen.findByText(/^2 笔/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '看「雾川药妆的小物」' })).toBeInTheDocument()
    await user.selectOptions(screen.getByLabelText('退税'), '')
    await user.selectOptions(screen.getByLabelText('谁的'), tuan)
    expect(await screen.findByText(/团团的份额合计 CN¥1,411.66/)).toBeInTheDocument()
    await user.selectOptions(screen.getByLabelText('谁的'), '')
    await user.selectOptions(screen.getByLabelText('日期'), db.expenses[0]?.date ?? '')
    expect(await screen.findByText(/^1 笔/)).toBeInTheDocument()
    await user.selectOptions(screen.getByLabelText('类别'), 'food')
    expect(await screen.findByText('没有符合条件的账。')).toBeInTheDocument()
  })
})
