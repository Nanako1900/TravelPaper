import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { row, stored } from './testUtils'

const path = routes.bookings(SAMPLE.bookId)

describe('BookingsPage edit, delete, add', () => {
  it('edits a booking with If-Match, then undoes the edit', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    await user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    const sheet = await screen.findByRole('dialog', { name: '改预订项' })
    const title = within(sheet).getByLabelText('要订什么')
    await user.clear(title)
    await user.type(title, '办两张电话卡')
    await user.selectOptions(within(sheet).getByLabelText('谁负责'), SAMPLE.members.he)
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(within(row('办两张电话卡')).getByText('小禾 负责')).toBeInTheDocument()
    expect(screen.getByText('已保存')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.sim)).toMatchObject({ title: '办两张电话卡', version: 2 })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('办电话卡')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.sim).assignee_member_id).toBeNull()
  })

  it('requires a title', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    await user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    const sheet = await screen.findByRole('dialog')
    await user.clear(within(sheet).getByLabelText('要订什么'))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('写一下要订什么')).toBeInTheDocument()
    expect(within(sheet).getByLabelText('要订什么')).toHaveAttribute('aria-invalid', 'true')
  })

  it('shows who changed it when an edit hits a newer version, and can keep mine', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    // 小禾 edits the same booking after the page loaded.
    const i = db.bookings.findIndex((b) => b.id === SAMPLE.bookings.sim)
    const old = db.bookings[i]
    if (!old) throw new Error('fixture')
    db.bookings[i] = { ...old, version: 2, note: '机场柜台', updated_by_member_id: SAMPLE.members.he } as typeof old

    await user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText('要订什么'), '（两张）')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    const alert = await within(row('办电话卡')).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('机场柜台')
    // The sheet closes when the write settles; wait for it rather than assume the same render.
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(stored(SAMPLE.bookings.sim).title).toBe('办电话卡（两张）'))
    // Only the field I changed was re-applied; 小禾's note stays.
    expect(stored(SAMPLE.bookings.sim).note).toBe('机场柜台')
  })

  it('deletes a booking into the trash, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    await user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))

    await waitFor(() => expect(screen.queryByText('办电话卡')).not.toBeInTheDocument())
    expect(screen.getByText('已删除')).toBeInTheDocument()
    expect(db.trash.some((t) => t.value.id === SAMPLE.bookings.sim)).toBe(true)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('办电话卡')).toBeInTheDocument()
    expect(db.trash.some((t) => t.value.id === SAMPLE.bookings.sim)).toBe(false)
  })

  it('adds a booking that is not tied to an itinerary item, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    await user.click(screen.getByRole('button', { name: '加一项' }))
    const sheet = await screen.findByRole('dialog', { name: '加一项预订' })
    await user.click(within(sheet).getByRole('button', { name: '加上' }))
    expect(await within(sheet).findByText('写一下要订什么')).toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('要订什么'), '填入境申报')
    await user.click(within(sheet).getByRole('button', { name: '加上' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByText('填入境申报')).toBeInTheDocument()
    expect(screen.getByText('已加上')).toBeInTheDocument()
    expect(db.bookings.find((b) => b.title === '填入境申报')?.item_id).toBeNull()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(screen.queryByText('填入境申报')).not.toBeInTheDocument())
  })
})
