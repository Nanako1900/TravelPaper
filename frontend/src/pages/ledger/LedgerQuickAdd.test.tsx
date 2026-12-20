import { screen, waitFor, within } from '@testing-library/react'
import { delay, http } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { emptyLedger, latest, openAddSheet, picker, saveSheet } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
const { me, he } = SAMPLE.members

describe('记一笔 at the till: the quick path', () => {
  beforeEach(emptyLedger)

  it('stays open after 记下: 再记一笔 keeps who paid, who shares and the category, and clears the rest', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '1200')
    await user.click(within(picker(sheet, '谁付的')).getByRole('radio', { name: '小禾' }))
    await user.click(within(picker(sheet, '谁分')).getByRole('checkbox', { name: '团团' }))
    await user.click(within(within(sheet).getByRole('group', { name: '类别' })).getByRole('radio', { name: '吃' }))
    await user.type(within(sheet).getByLabelText(/说明/), '拉面')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))

    const status = await within(sheet).findByRole('status')
    expect(status).toHaveTextContent('已记下')
    expect(status).toHaveTextContent('JP¥1,200 · 拉面')
    expect(db.expenses).toHaveLength(1)

    await user.click(within(sheet).getByRole('button', { name: '再记一笔' }))
    expect(within(sheet).getByLabelText('金额')).toHaveValue('')
    expect(within(sheet).getByLabelText('金额')).toHaveFocus()
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('')
    expect(within(picker(sheet, '谁付的')).getByRole('radio', { name: '小禾' })).toBeChecked()
    expect(within(picker(sheet, '谁分')).getByRole('checkbox', { name: '团团' })).not.toBeChecked()
    expect(within(sheet).getByRole('radio', { name: '吃' })).toBeChecked()
    // No description: the placeholder says what it will be called.
    expect(within(sheet).getByLabelText(/说明/)).toHaveAttribute('placeholder', '不填就记成「吃」')

    await user.type(within(sheet).getByLabelText('金额'), '600')
    await saveSheet(user, sheet)
    expect(db.expenses).toHaveLength(2)
    expect(latest()).toMatchObject({
      amount: { amount: 600, currency: 'JPY' },
      payers: [{ member_id: he, amount: 600 }],
      split: { mode: 'subset', parts: [{ member_id: me }, { member_id: he }] },
      category: 'food',
      description: null,
    })
    expect(await screen.findByRole('button', { name: '看「吃」' })).toBeInTheDocument()
  })

  it('takes it back with 撤回 and puts the typed values back in the form', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '800')
    await user.type(within(sheet).getByLabelText(/说明/), '咖啡')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    await user.click(await within(sheet).findByRole('button', { name: '撤回' }))

    await waitFor(() => expect(db.expenses).toHaveLength(0))
    expect(within(sheet).getByLabelText('金额')).toHaveValue('800')
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('咖啡')
    expect(within(sheet).getByRole('button', { name: '记下' })).toBeInTheDocument()
  })

  it('remembers the last category on this device for the next 记一笔', async () => {
    const { user } = renderApp(path)
    let sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '500')
    await user.click(within(sheet).getByRole('radio', { name: '交通' }))
    await saveSheet(user, sheet)
    expect(latest().category).toBe('transport')

    sheet = await openAddSheet(user)
    expect(within(sheet).getByRole('radio', { name: '交通' })).toBeChecked()
  })

  it('switches currency with one tap, the book’s two first', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    const currencies = within(sheet).getByRole('radiogroup', { name: '币种' })
    expect(
      within(currencies)
        .getAllByRole('radio')
        .map((r) => r.parentElement?.textContent),
    ).toEqual(['JPY', 'CNY'])
    await user.type(within(sheet).getByLabelText('金额'), '30')
    await user.click(within(currencies).getByRole('radio', { name: 'CNY' }))
    await saveSheet(user, sheet)
    expect(latest().amount).toEqual({ amount: 3000, currency: 'CNY' })
  })

  it('keeps everything typed when saving fails, says why, and saves on the next try', async () => {
    server.use(http.post(api('/books/:bookId/expenses'), () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '2500')
    await user.type(within(sheet).getByLabelText(/说明/), '门票')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))

    expect(await within(sheet).findByRole('alert')).toHaveTextContent('服务器出了点问题')
    expect(within(sheet).getByLabelText('金额')).toHaveValue('2500')
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('门票')
    await saveSheet(user, sheet)
    expect(latest()).toMatchObject({ amount: { amount: 2500, currency: 'JPY' }, description: '门票' })
  })

  it('shows that it is saving and ignores a second tap meanwhile', async () => {
    server.use(
      http.post(
        api('/books/:bookId/expenses'),
        async () => {
          await delay(150)
          return undefined
        },
        { once: true },
      ),
    )
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '100')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    const busy = within(sheet).getByRole('button', { name: '正在记…' })
    expect(busy).toBeDisabled()
    await user.click(busy)
    await within(sheet).findByRole('button', { name: '再记一笔' })
    expect(db.expenses).toHaveLength(1)
  })

  it('opens an expense split by shares with 更多 already shown', async () => {
    const { user } = renderApp(path)
    let sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '4000')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.click(within(sheet).getByRole('radio', { name: '按份数' }))
    await saveSheet(user, sheet)

    await user.click(await screen.findByRole('button', { name: '看「其他」' }))
    sheet = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(within(sheet).getByRole('button', { name: '收起' })).toHaveAttribute('aria-expanded', 'true')
    expect(within(sheet).getByRole('radio', { name: '按份数' })).toBeChecked()
    expect(within(sheet).getByText('按份数，在「更多」里改')).toBeInTheDocument()
  })
})

describe('记一笔 with a receipt', () => {
  beforeEach(emptyLedger)
  useFetchUploads()

  it('uploads the picture onto the new expense, and one 撤回 takes back both', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '980')
    await user.upload(within(sheet).getByLabelText('拍小票'), pngFile('小票.png'))
    expect(within(sheet).getByText('小票：小票.png')).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '记下' }))

    expect(await within(sheet).findByText('小票也传好了。')).toBeInTheDocument()
    const expense = latest()
    const receipt = db.attachments.find((a) => a.filename === '小票.png')
    expect(receipt?.target).toEqual({ type: 'expense', id: expense.id })

    await user.click(within(sheet).getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(db.expenses).toHaveLength(0))
    expect(db.attachments.some((a) => a.filename === '小票.png' && a.target?.id === expense.id)).toBe(false)
    // The picture is back in the form, ready to go again.
    expect(within(sheet).getByText('小票：小票.png')).toBeInTheDocument()
  })

  it('keeps the expense and offers another try when only the receipt fails', async () => {
    server.use(http.post(api('/books/:bookId/attachments'), () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '980')
    await user.upload(within(sheet).getByLabelText('拍小票'), pngFile('小票.png'))
    await user.click(within(sheet).getByRole('button', { name: '记下' }))

    expect(await within(sheet).findByText(/账记下了，小票没传上/)).toBeInTheDocument()
    expect(db.expenses).toHaveLength(1)
    await user.click(within(sheet).getByRole('button', { name: '再传一次' }))
    expect(await within(sheet).findByText('小票也传好了。')).toBeInTheDocument()
  })
})
