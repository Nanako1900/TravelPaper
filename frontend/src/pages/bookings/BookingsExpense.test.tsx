import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { row, stored } from './testUtils'

const path = routes.bookings(SAMPLE.bookId)

describe('记到账本 when marking a booking as booked', () => {
  it('records the paid amount (record_expense) and shows it in the 记一笔 sheet to check the split', async () => {
    const { user } = renderApp(path)
    await user.click(
      within(await screen.findByText('星原山庄 2 晚').then(() => row('星原山庄 2 晚'))).getByRole('button', {
        name: '我来订',
      }),
    )
    await user.click(await within(row('星原山庄 2 晚')).findByRole('button', { name: '标为已订' }))
    const sheet = await screen.findByRole('dialog', { name: '标为已订：星原山庄 2 晚' })
    await user.click(within(sheet).getByRole('switch', { name: '记到账本' }))
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))
    expect(await within(sheet).findByText('填了实付金额才能记到账本')).toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('实付金额'), '45000')
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))

    const expenseSheet = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(screen.getByText('已标为已订，也记到账本了')).toBeInTheDocument()
    expect(within(expenseSheet).getByLabelText('金额')).toHaveValue('45000')
    expect(within(expenseSheet).getByLabelText(/说明/)).toHaveValue('星原山庄 2 晚')
    for (const box of within(within(expenseSheet).getByRole('group', { name: '谁分' })).getAllByRole('checkbox'))
      expect(box).toBeChecked()

    const booking = stored(SAMPLE.bookings.hotelB)
    expect(booking.status).toBe('booked')
    const expense = db.expenses.find((e) => e.id === booking.expense_id)
    expect(expense).toMatchObject({ booking_id: SAMPLE.bookings.hotelB, amount: { amount: 45000, currency: 'JPY' } })

    await user.click(within(expenseSheet).getByRole('button', { name: '更多' }))
    await user.click(within(expenseSheet).getByRole('radio', { name: '按份数' }))
    const tuan = within(expenseSheet).getByLabelText('团团的份数')
    await user.clear(tuan)
    await user.type(tuan, '0')
    await user.click(within(expenseSheet).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(db.expenses.find((e) => e.id === booking.expense_id)?.split.mode).toBe('shares')
  })

  it('leaves the ledger alone when 记到账本 is off', async () => {
    const before = db.expenses.length
    const { user } = renderApp(path)
    await user.click(
      await within(await screen.findByText('雾川到星原的特急').then(() => row('雾川到星原的特急'))).findByRole(
        'button',
        { name: '标为已订' },
      ),
    )
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText('实付金额'), '14400')
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('已标为已订')).toBeInTheDocument()
    expect(db.expenses).toHaveLength(before)
    expect(stored(SAMPLE.bookings.train).expense_id).toBeNull()
  })

  it('undoing the mark also takes the recorded expense back', async () => {
    const before = db.expenses.length
    const { user } = renderApp(path)
    await user.click(
      await within(await screen.findByText('雾川到星原的特急').then(() => row('雾川到星原的特急'))).findByRole(
        'button',
        { name: '标为已订' },
      ),
    )
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText('实付金额'), '14400')
    await user.click(within(sheet).getByRole('switch', { name: '记到账本' }))
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))
    const expenseSheet = await screen.findByRole('dialog', { name: '改这笔账' })
    expect(db.expenses).toHaveLength(before + 1)
    await user.click(within(expenseSheet).getByRole('button', { name: '关闭面板' }))
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(db.expenses).toHaveLength(before))
    expect(stored(SAMPLE.bookings.train).status).toBe('todo')
  })
})
