import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { seedPayee } from '@/mocks/fixtures/payee'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'
import { emptyLedger, expectNet, saveSheet, stored, viewAsHe } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
const E = SAMPLE_LEDGER.expenses

describe('账本 at a glance', () => {
  it('says in one sentence what I owe, the refunds on the way, and what cannot be converted', async () => {
    renderApp(path)
    expect(await screen.findByText('你还欠大家 CN¥1,142.02')).toBeInTheDocument()
    expect(screen.getByText('你还欠大家 CN¥1,142.02').parentElement).toHaveTextContent('应付 -CN¥1,142.02')
    const refunds = within(screen.getByRole('table', { name: '还没到账的退税' }))
    expect(refunds.getByRole('row', { name: '我的 CN¥97.00 CN¥20.37' })).toBeInTheDocument()
    expect(refunds.getByRole('row', { name: '共同的 CN¥72.75 CN¥20.37' })).toBeInTheDocument()
    expect(screen.getByText('两行有重叠，不能相加。')).toBeInTheDocument()
    expect(await screen.findByText(/有 1 笔换算不了，没算进余额。/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '退税清单' })).toHaveAttribute('href', routes.taxRefunds(SAMPLE.bookId))
    await expectNet('阿树（你）', '垫了 CN¥827.42 · 该出 CN¥1,969.44')
    await expectNet('小禾', '+CN¥1,942.58')
    await expectNet('团团', '-CN¥800.56')
    expect(screen.getByText('下一笔建议团团来付，目前垫得最少。')).toBeInTheDocument()
    expect(
      within(await screen.findByRole('button', { name: '看「雾川百货的外套」' })).getByText('只算你自己的'),
    ).toBeInTheDocument()
  })

  it('shows 小禾 their own part of the refunds, not my personal purchase, and what could not be counted', async () => {
    seedPayee()
    renderApp(path)
    const refunds = within(await screen.findByRole('table', { name: '还没到账的退税' }))
    expect(refunds.getByRole('row', { name: '我的 CN¥72.75 CN¥0.00' })).toBeInTheDocument()
    expect(refunds.getByRole('row', { name: '共同的 CN¥72.75 CN¥20.37' })).toBeInTheDocument()
    expect(screen.getByText('还没有汇率，没算进来：我的 1 笔，共同的 1 笔。')).toBeInTheDocument()
    expect(screen.getByText('不知道退税门槛，没算进来：我的 1 笔，共同的 1 笔。')).toBeInTheDocument()
  })

  it('shows no refund table when no refund is still to come', async () => {
    for (const e of db.expenses) e.tax_refund = null
    renderApp(path)
    expect(await screen.findByText(/^你还欠大家/)).toBeInTheDocument()
    expect(screen.queryByRole('table', { name: '还没到账的退税' })).not.toBeInTheDocument()
  })

  it('tells 小禾 how much the others owe them', async () => {
    viewAsHe()
    renderApp(path)
    expect(await screen.findByText('大家一共还欠你 CN¥1,942.58')).toBeInTheDocument()
    expect(screen.queryByText('雾川百货的外套')).not.toBeInTheDocument()
  })

  it('says 已结清 when every net is zero and nothing waits to be confirmed', async () => {
    db.expenses = db.expenses.filter((e) => e.id === E.lunch)
    const at = new Date().toISOString()
    const base = { book_id: SAMPLE.bookId, version: 1, created_at: at, updated_at: at, status: 'confirmed' as const }
    db.transfers = [
      {
        ...base,
        id: 't1',
        updated_by_member_id: SAMPLE.members.he,
        from_member_id: SAMPLE.members.he,
        to_member_id: SAMPLE.members.me,
        amount: { amount: 5335, currency: 'CNY' },
      },
      {
        ...base,
        id: 't2',
        updated_by_member_id: SAMPLE.members.me,
        from_member_id: SAMPLE.members.tuan,
        to_member_id: SAMPLE.members.me,
        amount: { amount: 5335, currency: 'CNY' },
      },
    ]
    renderApp(path)
    expect(await screen.findByText('大家的账都清了。之后再记账，账本会重新打开。')).toBeInTheDocument()
    expect(screen.getAllByText('已结清').length).toBeGreaterThan(0)
  })

  it('shows the empty state with the two ways in', async () => {
    emptyLedger()
    const { user } = renderApp(path)
    expect(await screen.findByText('还没有记账。')).toBeInTheDocument()
    // The list below loads its own pages after the summary.
    expect(await screen.findByText(/还没有记账。手动记一笔/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '加一项' }))
    expect(await screen.findByRole('dialog', { name: '记一笔' })).toBeInTheDocument()
  })

  it('shows a skeleton while loading', async () => {
    setScenario('slow')
    renderApp(path)
    // The router's first-load placeholder is replaced by the page's own skeleton: look again each time.
    await waitFor(() => expect(screen.getByText('正在加载')).toBeInTheDocument())
    expect(await screen.findByText('你还欠大家 CN¥1,142.02', {}, { timeout: 4000 })).toBeInTheDocument()
  })

  it('shows an error with 重试', async () => {
    setScenario('error')
    const { user } = renderApp(path)
    expect(await screen.findByText('没能加载出来。')).toBeInTheDocument()
    setScenario('default')
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('你还欠大家 CN¥1,142.02')).toBeInTheDocument()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = renderApp(path)
    await screen.findByText('你还欠大家 CN¥1,142.02')
    expect(screen.queryByRole('button', { name: '记一笔' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '标为已转' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '改 JPY 的汇率' })).not.toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '这笔账' })
    expect(within(sheet).getByText('这本书已归档，只能看。')).toBeInTheDocument()
    expect(within(sheet).getByLabelText('金额')).toBeDisabled()
    expect(within(sheet).queryByRole('button', { name: '保存' })).not.toBeInTheDocument()
    expect(within(sheet).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
  })
})

describe('明细: edit, delete, conflicts', () => {
  it('edits an expense with If-Match, then undoes it', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(within(sheet).getByLabelText('金额')).toHaveValue('3300')
    const amount = within(sheet).getByLabelText('金额')
    await user.clear(amount)
    await user.type(amount, '3600')
    await saveSheet(user, sheet, '保存')
    expect(screen.getByText('已保存')).toBeInTheDocument()
    expect(stored(E.lunch)).toMatchObject({ version: 2, amount: { amount: 3600 }, payers: [{ amount: 3600 }] })
    // 300 JPY more: I paid CN¥14.55 more and owe CN¥4.85 of it.
    await expectNet('阿树（你）', '-CN¥1,132.32')

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await expectNet('阿树（你）', '-CN¥1,142.02')
    expect(stored(E.lunch).amount.amount).toBe(3300)
  })

  it('keeps the part of someone who left when the split was not touched, and shows them in it', async () => {
    const tuan = db.members.find((m) => m.id === SAMPLE.members.tuan)
    if (tuan) tuan.status = 'left'
    const before = structuredClone(stored(E.dinner).split)
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「河边晚饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(await within(sheet).findByRole('checkbox', { name: '团团' })).toBeChecked()
    await user.type(within(sheet).getByLabelText('说明'), '（补）')
    await saveSheet(user, sheet, '保存')
    expect(stored(E.dinner)).toMatchObject({ version: 2, description: '河边晚饭（补）' })
    expect(stored(E.dinner).split).toEqual(before)
  })

  it('says there is nothing to save when nothing changed', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('没有要保存的改动。')).toBeInTheDocument()
    expect(stored(E.lunch).version).toBe(1)
  })

  it('shows who changed it on a version conflict, and can keep mine on top of theirs', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    // 小禾 renames it after the sheet opened.
    Object.assign(stored(E.lunch), { description: '早市午饭', version: 2, updated_by_member_id: SAMPLE.members.he })
    const amount = within(sheet).getByLabelText('金额')
    await user.clear(amount)
    await user.type(amount, '3600')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('早市午饭 JP¥3,300')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(stored(E.lunch)).toMatchObject({ description: '早市午饭', amount: { amount: 3600 }, version: 3 })
  })

  it('can take their version instead', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    Object.assign(stored(E.lunch), { description: '早市午饭', version: 2, updated_by_member_id: SAMPLE.members.he })
    await user.type(within(sheet).getByLabelText(/说明/), '（两个人）')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    await user.click(within(await within(sheet).findByRole('alert')).getByRole('button', { name: '用对方的' }))
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('早市午饭')
    expect(stored(E.lunch).version).toBe(2)
  })

  it('deletes into the trash, then undoes it', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    await user.click(within(sheet).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: '看「市场午饭」' })).not.toBeInTheDocument())
    expect(screen.getByText('已删除')).toBeInTheDocument()
    expect(db.trash.some((t) => t.value.id === E.lunch)).toBe(true)
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('button', { name: '看「市场午饭」' })).toBeInTheDocument()
  })

  it('says why the server refused a write instead of failing silently', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    const book = db.books[0]
    if (book) book.archived = true
    await user.type(within(sheet).getByLabelText(/说明/), '！')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('这本书已归档，只能看，不能改。')).toBeInTheDocument()
  })
})

describe('a saved expense stays shared or personal', () => {
  it('offers no switch between 只是我自己的 and a split once it is saved', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '看「市场午饭」' }))
    const shared = await screen.findByRole('dialog', { name: '改这笔账' })
    await user.click(within(shared).getByRole('button', { name: '更多' }))
    expect(within(shared).getByRole('radio', { name: '只是我自己的' })).toBeDisabled()
    expect(within(shared).getByRole('radio', { name: '按份数' })).toBeEnabled()
    expect(within(shared).getByText(/记好之后不能在「只是我自己的」和分摊之间切换/)).toBeInTheDocument()
    await user.click(within(shared).getByRole('button', { name: '关闭面板' }))

    await user.click(await screen.findByRole('button', { name: '看「雾川百货的外套」' }))
    const personal = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(within(personal).getByRole('radio', { name: '只是我自己的' })).toBeEnabled()
    // A personal one opens with 更多 shown: it uses 只是我自己的.
    expect(within(personal).getByRole('radio', { name: '平分' })).toBeDisabled()
  })
})
