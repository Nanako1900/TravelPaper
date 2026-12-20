import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'
import { row, stored } from './testUtils'

const path = routes.bookings(SAMPLE.bookId)

function section(name: string): HTMLElement {
  const el = screen.getByRole('heading', { level: 2, name }).closest('section')
  if (!el) throw new Error(`no section ${name}`)
  return el
}

describe('BookingsPage', () => {
  it('shows a skeleton, then groups: yours or unclaimed, others, done', async () => {
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(await screen.findByRole('heading', { level: 1, name: '预订清单' })).toBeInTheDocument()
    await waitForPage()

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(['轮到你', '别人在订', '订好了和不用了'])
    const yours = within(section('轮到你'))
    expect(yours.getByText('雾川到星原的特急')).toBeInTheDocument()
    expect(yours.getByText('星原山庄 2 晚')).toBeInTheDocument()
    expect(yours.getByText('办电话卡')).toBeInTheDocument()
    expect(within(section('别人在订')).getByText('河边食堂订位')).toBeInTheDocument()
    expect(within(section('别人在订')).getByText('团团 负责')).toBeInTheDocument()
    expect(within(section('订好了和不用了')).getByText('河畔旅舍 2 晚')).toBeInTheDocument()
    expect(within(row('河畔旅舍 2 晚')).getByText('小禾订好了')).toBeInTheDocument()
  })

  it('marks a close deadline in words, not only by color', async () => {
    renderApp(path)
    await screen.findByText('星原山庄 2 晚')
    const hotel = within(row('星原山庄 2 晚'))
    expect(hotel.getByText(/^最晚 \d+\/\d+ 订 · 还剩 3 天$/)).toBeInTheDocument()
    expect(hotel.getByText(/^\d+\/\d+ 前可以免费取消$/)).toBeInTheDocument()
    expect(within(row('雾川到星原的特急')).getByText(/^最晚 \d+\/\d+ 订$/)).toBeInTheDocument()
    expect(hotel.getByText('待订')).toBeInTheDocument()
  })

  it('claims a booking, keeps it in place, and undoes it from the toast', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原山庄 2 晚')
    await user.click(within(row('星原山庄 2 晚')).getByRole('button', { name: '我来订' }))

    await waitFor(() => expect(within(row('星原山庄 2 晚')).getByText('你负责')).toBeInTheDocument())
    expect(screen.getByText('已认领')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.hotelB).assignee_member_id).toBe(SAMPLE.members.me)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(within(row('星原山庄 2 晚')).getByText('还没人认领')).toBeInTheDocument())
    expect(stored(SAMPLE.bookings.hotelB).assignee_member_id).toBeNull()
    expect(await screen.findByText('已撤回')).toBeInTheDocument()
  })

  it('shows the conflict notice when someone claimed first, and lets the user choose', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原手作工坊')
    await user.click(within(row('星原手作工坊')).getByRole('button', { name: '我来订' }))

    const alert = await within(row('星原手作工坊')).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('小禾 负责')
    await user.click(within(alert).getByRole('button', { name: '还是我来订' }))
    await waitFor(() => expect(within(row('星原手作工坊')).queryByRole('alert')).not.toBeInTheDocument())
    expect(stored(SAMPLE.bookings.workshop).assignee_member_id).toBe(SAMPLE.members.me)
  })

  it('gives up a claim from the edit sheet, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川到星原的特急')
    await user.click(screen.getByRole('button', { name: '改「雾川到星原的特急」' }))
    const sheet = await screen.findByRole('dialog', { name: '改预订项' })
    await user.click(within(sheet).getByRole('button', { name: '放弃认领' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(within(row('雾川到星原的特急')).getByText('还没人认领')).toBeInTheDocument()
    expect(screen.getByText('已放弃认领')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.train).assignee_member_id).toBeNull()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(SAMPLE.bookings.train).assignee_member_id).toBe(SAMPLE.members.me))
  })

  it('marks as booked with the paid amount and confirmation number, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川到星原的特急')
    await user.click(within(row('雾川到星原的特急')).getByRole('button', { name: '标为已订' }))
    const sheet = await screen.findByRole('dialog', { name: '标为已订：雾川到星原的特急' })

    await user.type(within(sheet).getByLabelText('实付金额'), '12.5')
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))
    expect(await within(sheet).findByText('写一个整数，比如 36000')).toBeInTheDocument()

    await user.clear(within(sheet).getByLabelText('实付金额'))
    await user.type(within(sheet).getByLabelText('实付金额'), '14,400')
    await user.type(within(sheet).getByLabelText('确认号'), 'TP-2048')
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const train = within(row('雾川到星原的特急'))
    expect(train.getByText('已订')).toBeInTheDocument()
    expect(train.getByText('实付 JP¥14,400 · 确认号 TP-2048')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.train)).toMatchObject({
      status: 'booked',
      paid: { amount: 14400, currency: 'JPY' },
      confirmation_no: 'TP-2048',
    })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(SAMPLE.bookings.train).status).toBe('todo'))
  })

  it('marks as booked with nothing filled in', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川到星原的特急')
    await user.click(within(row('雾川到星原的特急')).getByRole('button', { name: '标为已订' }))
    const sheet = await screen.findByRole('dialog')
    await user.click(within(sheet).getByRole('button', { name: '标为已订' }))
    await waitFor(() => expect(stored(SAMPLE.bookings.train).status).toBe('booked'))
    expect(stored(SAMPLE.bookings.train).paid).toBeNull()
  })

  it('marks a booking as 不用了 and back', async () => {
    const { user } = renderApp(path)
    await screen.findByText('办电话卡')
    await user.click(screen.getByRole('button', { name: '改「办电话卡」' }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '不用了' }))

    await waitFor(() => expect(within(row('办电话卡')).getByText('不用了')).toBeInTheDocument())
    expect(screen.getByText('已标为不用了')).toBeInTheDocument()
    expect(stored(SAMPLE.bookings.sim).status).toBe('dropped')

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(SAMPLE.bookings.sim).status).toBe('todo'))
  })
})

describe('BookingsPage states', () => {
  it('shows the empty state with both ways in', async () => {
    db.bookings = []
    renderApp(path)
    expect(await screen.findByText(/还没有要订的东西/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '让 AI 填' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: '加一项' })).toHaveLength(2)
  })

  it('shows a Chinese error with 重试 and recovers', async () => {
    server.use(http.get('*/api/v1/books/:bookId/bookings', () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    expect(alert).not.toHaveTextContent('internal')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByText('星原山庄 2 晚')).toBeInTheDocument()
  })

  it('hides every write control in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(path)
    await screen.findByText('星原山庄 2 晚')
    expect(screen.getByRole('note')).toHaveTextContent('这本书已归档')
    expect(screen.queryByRole('button', { name: '我来订' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '标为已订' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^改/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '加一项' })).not.toBeInTheDocument()
  })
})
