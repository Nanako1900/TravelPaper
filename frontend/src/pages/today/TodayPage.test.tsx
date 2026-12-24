import { act, screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { DAYS_UNTIL_START, SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { holdResponse } from '@/test/holdResponse'
import { renderApp } from '@/test/render'

const path = routes.today(SAMPLE.bookId)

function bookingRow(title: string): HTMLElement {
  const row = screen.getByText(title).closest('li')
  if (!row) throw new Error(`no row for ${title}`)
  return row
}

describe('TodayPage (before departure)', () => {
  it('shows a skeleton, then the countdown, route, inbox and drift', async () => {
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')

    expect(
      await screen.findByRole('heading', { level: 1, name: `还有 ${DAYS_UNTIL_START} 天出发` }),
    ).toBeInTheDocument()
    const wuchuan = screen.getByText('雾川').closest('li')
    expect(wuchuan).toHaveTextContent('2 晚')
    expect(wuchuan).toHaveTextContent('河畔旅舍') // the stay on a line of its own, so a long name wraps there
    expect(screen.getByRole('heading', { name: '待整理 2 张' })).toBeInTheDocument()
    expect(screen.getByText('改了 6 处，其中 5 处经 AI')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: '主导航' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /今天/ })).toHaveAttribute('aria-current', 'page')
  })

  it("lists only bookings that are the viewer's turn", async () => {
    renderApp(path)
    await screen.findByText('雾川到星原的特急')
    expect(screen.getByText('星原山庄 2 晚')).toBeInTheDocument()
    expect(screen.queryByText('河畔旅舍 2 晚')).not.toBeInTheDocument() // booked by someone else
    expect(screen.queryByText('河边食堂订位')).not.toBeInTheDocument() // assigned to 团团
    expect(screen.getByText('还有 4 件没订')).toBeInTheDocument()
  })

  it('claims a booking, then undoes it from the toast', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原山庄 2 晚')
    await user.click(within(bookingRow('星原山庄 2 晚')).getByRole('button', { name: '我来订' }))

    await waitFor(() =>
      expect(within(bookingRow('星原山庄 2 晚')).getByRole('button', { name: '标为已订' })).toBeInTheDocument(),
    )
    expect(screen.getByText('已认领')).toBeInTheDocument()
    expect(db.bookings.find((b) => b.id === SAMPLE.bookings.hotelB)?.assignee_member_id).toBe(SAMPLE.members.me)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() =>
      expect(within(bookingRow('星原山庄 2 晚')).getByRole('button', { name: '我来订' })).toBeInTheDocument(),
    )
    expect(db.bookings.find((b) => b.id === SAMPLE.bookings.hotelB)?.assignee_member_id).toBeNull()
  })

  it('marks my booking as booked', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川到星原的特急')
    await user.click(within(bookingRow('雾川到星原的特急')).getByRole('button', { name: '标为已订' }))
    await waitFor(() => expect(within(bookingRow('雾川到星原的特急')).getByText('已订')).toBeInTheDocument())
    expect(screen.getByText('已标为已订')).toBeInTheDocument()
  })

  it('shows a version conflict with the other version and lets the user choose', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原手作工坊')
    await user.click(within(bookingRow('星原手作工坊')).getByRole('button', { name: '我来订' }))

    const alert = await within(bookingRow('星原手作工坊')).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('小禾 负责')

    await user.click(within(alert).getByRole('button', { name: '还是我来订' }))
    await waitFor(() => expect(within(bookingRow('星原手作工坊')).queryByRole('alert')).not.toBeInTheDocument())
    expect(db.bookings.find((b) => b.id === SAMPLE.bookings.workshop)?.assignee_member_id).toBe(SAMPLE.members.me)
  })

  it('can keep the other version instead', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原手作工坊')
    await user.click(within(bookingRow('星原手作工坊')).getByRole('button', { name: '我来订' }))
    const alert = await within(bookingRow('星原手作工坊')).findByRole('alert')
    await user.click(within(alert).getByRole('button', { name: '用对方的' }))
    expect(within(bookingRow('星原手作工坊')).queryByRole('alert')).not.toBeInTheDocument()
    expect(within(bookingRow('星原手作工坊')).getByText(/小禾 负责/)).toBeInTheDocument()
    expect(within(bookingRow('星原手作工坊')).queryByRole('button')).not.toBeInTheDocument()
  })

  it('says who marked it booked first, not who is responsible, and 还是标为已订 keeps their amount', async () => {
    const TRAIN = '雾川到星原的特急'
    const train = () => db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    const theirs = { status: 'booked', paid: { amount: 900, currency: 'JPY' }, confirmation_no: 'THEIRS-1' } as const
    const { user } = renderApp(path)
    await screen.findByText(TRAIN)
    Object.assign(train() ?? {}, { ...theirs, version: 2, updated_by_member_id: SAMPLE.members.he })
    await user.click(within(bookingRow(TRAIN)).getByRole('button', { name: '标为已订' }))
    const alert = await within(bookingRow(TRAIN)).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(train()).toMatchObject({ ...theirs, version: 2 })
    await user.click(within(alert).getByRole('button', { name: '还是标为已订' }))
    await waitFor(() => expect(within(bookingRow(TRAIN)).queryByRole('alert')).not.toBeInTheDocument())
    expect(train()).toMatchObject(theirs)
  })

  it('says 标为已订 was not saved when the conflict comes after I left the page', async () => {
    const { user, router } = renderApp(path)
    await screen.findByText('雾川到星原的特急')
    const train = db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    Object.assign(train ?? {}, { status: 'booked', version: 2, updated_by_member_id: SAMPLE.members.he })
    const { answered, release } = holdResponse('POST')
    await user.click(within(bookingRow('雾川到星原的特急')).getByRole('button', { name: '标为已订' }))
    expect(await answered).toBe(409)
    await act(() => router.navigate(routes.bookings(SAMPLE.bookId)))
    await release()
    expect(screen.getByText('刚才的改动没有保存，有人先改过。')).toBeInTheDocument()
  })

  it('previews the departure day with its check hint', async () => {
    renderApp(path)
    expect(await screen.findByText('到雾川站')).toBeInTheDocument()
    expect(screen.getByText('最后一段回住处比较晚，确认一下末班车。')).toBeInTheDocument()
  })

  it('shows a Chinese error with 重试 and recovers', async () => {
    server.use(http.get('*/api/v1/books/:bookId', () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    expect(alert).not.toHaveTextContent('internal')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { level: 1, name: /天出发/ })).toBeInTheDocument()
  })

  it('makes an archived book read-only with a banner', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(path)
    expect(await screen.findByRole('note')).toHaveTextContent('这本书已归档')
    await screen.findByText('星原山庄 2 晚')
    expect(screen.queryByRole('button', { name: '我来订' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '邀请' })).not.toBeInTheDocument()
  })
})
