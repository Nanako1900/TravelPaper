import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { emptyLedger, expectNet, expenseRow, latest, openAddSheet, picker, saveSheet } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
const { me, he, tuan } = SAMPLE.members

// 1 JPY = 0.0485 CNY in the fixture; amounts below are typed in JPY unless said.
describe('记一笔: every way to split, end to end with the balances', () => {
  beforeEach(emptyLedger)

  it('records with only an amount: local currency, paid by me, everyone equally, today', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    expect(within(sheet).getByLabelText('金额')).toHaveFocus()
    expect(within(sheet).getByRole('radio', { name: 'JPY' })).toBeChecked()
    expect(within(picker(sheet, '谁付的')).getByRole('radio', { name: '阿树（你）' })).toBeChecked()
    for (const box of within(picker(sheet, '谁分')).getAllByRole('checkbox')) expect(box).toBeChecked()
    await user.type(within(sheet).getByLabelText('金额'), '3000')
    expect(within(sheet).getByText('3 个人，每人 JP¥1,000')).toBeInTheDocument()
    await saveSheet(user, sheet)

    expect(screen.getByText('已记下')).toBeInTheDocument()
    // 3,000 JPY → CN¥145.50, CN¥48.50 each.
    await expectNet('阿树（你）', '+CN¥97.00')
    await expectNet('小禾', '-CN¥48.50')
    await expectNet('团团', '-CN¥48.50')
    expect(screen.getByText('大家一共还欠你 CN¥97.00')).toBeInTheDocument()
    expect(latest()).toMatchObject({
      amount: { amount: 3000, currency: 'JPY' },
      payers: [{ member_id: me, amount: 3000 }],
      split: { mode: 'equal' },
      description: null,
      category: 'other',
    })
    // No description: the list names it by its category.
    expect(await screen.findByRole('button', { name: '看「其他」' })).toBeInTheDocument()
  })

  it('splits among some people only', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '1000')
    await user.click(within(picker(sheet, '谁分')).getByRole('checkbox', { name: '团团' }))
    expect(within(sheet).getByText('2 个人，每人 JP¥500')).toBeInTheDocument()
    await saveSheet(user, sheet)
    await expectNet('阿树（你）', '+CN¥24.25')
    await expectNet('小禾', '-CN¥24.25')
    await expectNet('团团', '两清')
    expect(latest().split).toEqual({ mode: 'subset', parts: [{ member_id: me }, { member_id: he }] })
  })

  it('needs at least one person in a subset', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '1000')
    for (const name of ['阿树（你）', '小禾', '团团'])
      await user.click(within(picker(sheet, '谁分')).getByRole('checkbox', { name }))
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    expect(await within(sheet).findByText('至少选一个人')).toBeInTheDocument()
  })

  it('splits by shares, 2 : 1 : 1', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '4000')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.click(within(sheet).getByRole('radio', { name: '按份数' }))
    const mine = within(sheet).getByLabelText('阿树（你）的份数')
    await user.clear(mine)
    await user.type(mine, '2')
    expect(within(sheet).getByText('约 JP¥2,000')).toBeInTheDocument()
    await saveSheet(user, sheet)
    // 4,000 JPY → CN¥194.00: 97.00 / 48.50 / 48.50.
    await expectNet('阿树（你）', '+CN¥97.00')
    await expectNet('小禾', '-CN¥48.50')
    await expectNet('团团', '-CN¥48.50')
    expect(latest().split.parts).toEqual([
      { member_id: me, shares: 2 },
      { member_id: he, shares: 1 },
      { member_id: tuan, shares: 1 },
    ])
  })

  it('splits by exact amounts, which must add up to the total, showing the gap while typing', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '6000')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.click(within(sheet).getByRole('radio', { name: '按金额' }))
    await user.type(within(sheet).getByLabelText('阿树（你）出多少'), '2000')
    expect(within(sheet).getByText('还差 JP¥4,000')).toBeInTheDocument()
    await user.type(within(sheet).getByLabelText('小禾出多少'), '2500')
    await user.type(within(sheet).getByLabelText('团团出多少'), '2000')
    expect(within(sheet).getByText('多了 JP¥500')).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    expect(await within(sheet).findByText('每人的数加起来要等于总额')).toBeInTheDocument()
    expect(within(sheet).getByText('有地方要改一下，看上面标出来的。')).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: '记一笔' })).toBeInTheDocument()

    const tuanInput = within(sheet).getByLabelText('团团出多少')
    await user.clear(tuanInput)
    await user.type(tuanInput, '1500')
    expect(within(sheet).getByText('正好等于总额')).toBeInTheDocument()
    await saveSheet(user, sheet)
    // 6,000 JPY → CN¥291.00, in proportion 2000 : 2500 : 1500.
    await expectNet('阿树（你）', '+CN¥194.00')
    await expectNet('小禾', '-CN¥121.25')
    await expectNet('团团', '-CN¥72.75')
  })

  it('keeps a personal expense out of the shares, and out of everyone else’s sight', async () => {
    const { user, unmount } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '2000')
    await user.type(within(sheet).getByLabelText(/说明/), '给自己买的围巾')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.click(within(sheet).getByRole('radio', { name: '只是我自己的' }))
    expect(within(sheet).queryByRole('group', { name: '谁付的' })).not.toBeInTheDocument()
    await saveSheet(user, sheet)

    const row = await screen.findByRole('button', { name: '看「给自己买的围巾」' })
    expect(within(row).getByText('只算你自己的')).toBeInTheDocument()
    await expectNet('阿树（你）', '两清')
    expect(screen.getByText('你这趟一共花了 CN¥97.00，含只算你自己的。')).toBeInTheDocument()
    unmount()

    // 小禾 opens the same ledger: no trace of it.
    const book = (await import('@/mocks/db')).db.books[0]
    if (book) book.me = he
    renderApp(path)
    expect(await screen.findByText('还没有记账。')).toBeInTheDocument()
    expect(screen.queryByText('给自己买的围巾')).not.toBeInTheDocument()
  })

  it('has a second payer under 更多', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '300')
    await user.click(within(sheet).getByRole('radio', { name: 'CNY' }))
    expect(within(sheet).queryByLabelText('第二个付款人')).not.toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.selectOptions(within(sheet).getByLabelText('第二个付款人'), he)
    await user.type(within(sheet).getByLabelText('第二个人付了多少'), '100')
    expect(within(sheet).getByText('你付 CN¥200.00')).toBeInTheDocument()
    await saveSheet(user, sheet)
    await expectNet('阿树（你）', '+CN¥100.00')
    await expectNet('小禾', '两清')
    await expectNet('团团', '-CN¥100.00')
    expect(latest().payers).toEqual([
      { member_id: me, amount: 20000 },
      { member_id: he, amount: 10000 },
    ])
  })

  it('uses 实际扣款 instead of the agreed rate', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '10000')
    await user.type(within(sheet).getByLabelText(/说明/), '刷卡的晚饭')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.type(within(sheet).getByLabelText('实际扣款（CNY）'), '500')
    await saveSheet(user, sheet)
    // Not 10,000 × 0.0485 = 485.00: the card was charged 500.00, split 166.67 / 166.67 / 166.66.
    expect(
      within(await screen.findByRole('button', { name: '看「刷卡的晚饭」' })).getByText('≈ CN¥500.00'),
    ).toBeInTheDocument()
    await expectNet('阿树（你）', '+CN¥333.33')
    await expectNet('小禾', '-CN¥166.67')
    await expectNet('团团', '-CN¥166.66')
  })

  it('says an amount without a rate cannot be converted, then converts it once a rate is agreed', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '25')
    await user.selectOptions(within(sheet).getByLabelText('其他币种'), 'USD')
    expect(within(sheet).getByText(/USD 还没有约定汇率/)).toBeInTheDocument()
    await user.type(within(sheet).getByLabelText(/说明/), '机场咖啡')
    await saveSheet(user, sheet)

    const row = await screen.findByRole('button', { name: '看「机场咖啡」' })
    expect(within(row).getByText('换算不了：还没有汇率')).toBeInTheDocument()
    expect(await screen.findByText(/有 1 笔换算不了，没算进余额。/)).toBeInTheDocument()
    expect(screen.getByText(/账里用到了 USD，还没有约定汇率/)).toBeInTheDocument()
    await expectNet('阿树（你）', '两清')

    await user.click(screen.getByRole('button', { name: '加 USD 的汇率' }))
    const rateSheet = await screen.findByRole('dialog', { name: 'USD 的汇率' })
    await user.type(within(rateSheet).getByLabelText('1 USD 折合多少 CNY'), '7.1')
    await user.click(within(rateSheet).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // $25.00 × 7.1 = CN¥177.50, 59.17 / 59.17 / 59.16.
    await expectNet('阿树（你）', '+CN¥118.33')
    expect(within(expenseRow('机场咖啡')).getByText('≈ CN¥177.50')).toBeInTheDocument()
    expect(screen.queryByText(/换算不了/)).not.toBeInTheDocument()
  })
})
