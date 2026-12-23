import { screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { emptyLedger, latest, openAddSheet, saveSheet } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)

describe('记一笔 with 退税', () => {
  beforeEach(emptyLedger)

  it('starts from the price, computes the estimate, lets me change it, and saves it pending customs', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.type(within(sheet).getByLabelText('金额'), '4620')
    await user.type(within(sheet).getByLabelText(/说明/), '药妆')
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    await user.click(within(sheet).getByRole('switch', { name: '退税' }))

    expect(within(sheet).getByLabelText('用谁的护照')).toHaveValue(SAMPLE.members.me)
    expect(within(sheet).getByLabelText('含税金额')).toHaveValue('4620')
    expect(within(sheet).getByRole('radio', { name: '10%' })).toBeChecked()
    const estimate = within(sheet).getByLabelText('预计退税')
    expect(estimate).toHaveValue('420')

    await user.click(within(sheet).getByRole('radio', { name: '8%' }))
    expect(estimate).toHaveValue('342')

    await user.clear(estimate)
    await user.type(estimate, '300')
    expect(within(sheet).getByText(/按税率算是 JP¥342/)).toBeInTheDocument()
    await user.click(within(sheet).getByRole('radio', { name: '10%' }))
    expect(estimate).toHaveValue('300')
    await user.click(within(sheet).getByRole('button', { name: '用算出来的' }))
    expect(estimate).toHaveValue('420')

    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    expect(await within(sheet).findByText('写一下店名')).toBeInTheDocument()
    await user.type(within(sheet).getByLabelText('店名'), '雾川药妆')
    await user.type(within(sheet).getByLabelText('怎么退回来'), '退到卡上')
    await saveSheet(user, sheet)

    expect(latest().tax_refund).toMatchObject({
      status: 'pending_customs',
      passport_member_id: SAMPLE.members.me,
      store: '雾川药妆',
      tax_rate: '0.10',
      tax_included: { amount: 4620, currency: 'JPY' },
      estimated_refund: { amount: 420, currency: 'JPY' },
      refund_method: '退到卡上',
    })
    // JP¥420 → CN¥20.37, and the shop's day is below the threshold: not on its way yet.
    expect(await screen.findByRole('row', { name: '我的 CN¥0.00 CN¥20.37' })).toBeInTheDocument()
    expect(db.expenses).toHaveLength(1)
  })

  it('asks for a valid amount before anything else', async () => {
    const { user } = renderApp(path)
    const sheet = await openAddSheet(user)
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    expect(await within(sheet).findByText('写一下金额')).toBeInTheDocument()
    expect(within(sheet).getByLabelText('金额')).toHaveAttribute('aria-invalid', 'true')
    await user.type(within(sheet).getByLabelText('金额'), '12.5')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))
    expect(await within(sheet).findByText('写一个整数，比如 3300')).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: '记一笔' })).toBeInTheDocument()
  })
})
