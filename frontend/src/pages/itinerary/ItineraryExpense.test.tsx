import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'
import { setViewport } from '@/test/viewport'

describe('记这一项的花费', () => {
  it('opens 记一笔 with the item’s title and people already filled in', async () => {
    const before = db.expenses.length
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(3)))
    await user.click(await screen.findByRole('button', { name: /手作工坊/ }))
    const editor = await screen.findByRole('dialog', { name: '改这一条' })
    await user.click(within(editor).getByRole('button', { name: '记这一项的花费' }))

    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(screen.queryByRole('dialog', { name: '改这一条' })).not.toBeInTheDocument()
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('手作工坊')
    expect(within(sheet).getByRole('radio', { name: '只算一部分人' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '阿树（你）' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '团团' })).toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '小禾' })).not.toBeChecked()
    expect(within(sheet).getByLabelText('类别')).toHaveValue('shop')

    await user.type(within(sheet).getByLabelText('金额'), '7000')
    await user.click(within(sheet).getByRole('button', { name: '记上' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('已记上')).toBeInTheDocument()
    expect(db.expenses).toHaveLength(before + 1)
    expect(db.expenses.at(-1)).toMatchObject({
      description: '手作工坊',
      item_id: dbItem('手作工坊').id,
      split: { mode: 'subset', parts: [{ member_id: SAMPLE.members.me }, { member_id: SAMPLE.members.tuan }] },
    })
  })

  it('splits among everyone when the item is for everyone, also on a wide screen', async () => {
    setViewport(1280)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /老街散步/ }))
    await user.click(await screen.findByRole('button', { name: '记这一项的花费' }))
    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(within(sheet).getByRole('radio', { name: '所有人均分' })).toBeChecked()
    expect(within(sheet).getByLabelText(/说明/)).toHaveValue('老街散步')
  })

  it('is not offered in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(3)))
    await user.click(await screen.findByRole('button', { name: /手作工坊/ }))
    await screen.findByRole('dialog', { name: '改这一条' })
    expect(screen.queryByRole('button', { name: '记这一项的花费' })).not.toBeInTheDocument()
  })
})
