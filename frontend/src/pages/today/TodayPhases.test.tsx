import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { formatDayLabel, formatMonthDay } from '@/lib/time'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { setToday } from '@/test/today'

const path = routes.today(SAMPLE.bookId)
const LAST = 4

const actions = () => screen.queryByRole('group', { name: '路上随手记' })
const region = (name: string) => screen.getByRole('region', { name })

describe('今天 — the phase follows the date at the destination', () => {
  it('the day before departure is still 出发前, without the trip buttons', async () => {
    setToday(tripDay(-1))
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '明天出发' })).toBeInTheDocument()
    expect(actions()).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: '出境前先办退税' })).not.toBeInTheDocument()
  })

  it('the first day is 路上: now, next, how to get there, tonight and the bookings', async () => {
    setToday(tripDay(0), '16:00')
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '今天在雾川' })).toBeInTheDocument()
    expect(screen.getByText(`路上 · 第 1 天 · ${formatDayLabel(tripDay(0))}`)).toBeInTheDocument()

    const next = await screen.findByRole('region', { name: '下一站' })
    expect(within(next).getByText('老街散步')).toBeInTheDocument()
    expect(within(next).getByText(/步行 · 约 15 分钟/)).toBeInTheDocument()
    expect(within(next).getByText('沿河往北')).toBeInTheDocument()
    expect(within(next).getByRole('link', { name: '看这一段' })).toHaveAttribute(
      'href',
      expect.stringContaining('google.com/maps'),
    )
    expect(within(next).getByRole('link', { name: '导航到 雾川老街' })).toBeInTheDocument()

    const plan = region('今天的安排')
    const now = within(plan).getByText('现在').closest('li') as HTMLElement
    expect(now).toHaveTextContent('入住河畔旅舍')
    expect(within(plan).getByText('下一站').closest('li')).toHaveTextContent('老街散步')

    const stay = region('今晚住')
    expect(stay).toHaveTextContent('河畔旅舍')
    expect(stay).toHaveTextContent('15:00 后入住')
    await waitFor(() => expect(stay).toHaveTextContent('确认号 SAMPLE-0001'))

    const shown = await screen.findByRole('region', { name: '今天要出示的' })
    expect(within(shown).getByText('河边食堂订位').closest('li')).toHaveTextContent('还没订')
    expect(within(shown).queryByText('河畔旅舍 2 晚')).not.toBeInTheDocument() // it is tonight's stay

    expect(actions()).toBeInTheDocument()
  })

  it("opens 记一笔 with today's date from the fixed buttons, on other book pages too", async () => {
    setToday(tripDay(1), '12:30')
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByRole('heading', { level: 1, name: '预订清单' })
    await user.click(
      within(await screen.findByRole('group', { name: '路上随手记' })).getByRole('button', { name: '记一笔' }),
    )
    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(within(sheet).getByLabelText('日期')).toHaveValue(tripDay(1))
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // 拍一张 opens the same sheet until the photo inbox exists.
    await user.click(within(actions() as HTMLElement).getByRole('button', { name: '拍一张' }))
    expect(await screen.findByRole('dialog', { name: '记一笔' })).toBeInTheDocument()
  })

  it('says when the day is done', async () => {
    setToday(tripDay(0), '21:00')
    renderApp(path)
    const next = await screen.findByRole('region', { name: '下一站' })
    expect(await within(next).findByText('今天的安排都走完了。')).toBeInTheDocument()
  })

  it('pins 出境前先办退税 the day before going home and on the day', async () => {
    setToday(tripDay(LAST - 1))
    const first = renderApp(path)
    expect(await screen.findByRole('region', { name: '出境前先办退税' })).toHaveTextContent(/明天 .+ 回程。/)
    first.unmount()

    setToday(tripDay(LAST), '09:00')
    renderApp(path)
    const block = await screen.findByRole('region', { name: '出境前先办退税' })
    expect(block).toHaveTextContent(/今天 .+ 回程。/)
    expect(block).toHaveTextContent('你带 2 样去办')
    expect(screen.getByRole('heading', { level: 1, name: '今天在星原' })).toBeInTheDocument()
    expect(actions()).toBeInTheDocument()
  })

  it('the day after is 回来后: what is left to settle and the trip book', async () => {
    const now = new Date().toISOString()
    db.transfers.push({
      id: 'sent-to-me',
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: now,
      updated_at: now,
      updated_by_member_id: SAMPLE.members.he,
      from_member_id: SAMPLE.members.he,
      to_member_id: SAMPLE.members.me,
      amount: { amount: 10000, currency: 'CNY' },
      status: 'sent',
    })
    setToday(tripDay(LAST + 1))
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '还有这些没了结' })).toBeInTheDocument()
    const settle = await screen.findByRole('region', { name: '结清' })
    expect(settle).toHaveTextContent(/大家一共还欠你|你还欠大家/)
    expect(settle).toHaveTextContent('小禾说已经转给你 CN¥100.00，等你确认收到')
    expect(within(settle).getByRole('link', { name: '去账本确认' })).toHaveAttribute(
      'href',
      routes.ledger(SAMPLE.bookId),
    )
    expect(region('退税')).toHaveTextContent(/退税在路上/)
    expect(within(region('这趟的旅书')).getByRole('link', { name: '翻开旅书' })).toHaveAttribute(
      'href',
      routes.book(SAMPLE.bookId),
    )
    expect(actions()).not.toBeInTheDocument()
    // The reminder for the transfer is listed too, worded by lib/attention.
    expect(await screen.findByRole('link', { name: '小禾说已经转给你了，等你确认收到' })).toBeInTheDocument()
  })

  it('keeps an archived book read-only on the road: no trip buttons', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    setToday(tripDay(2))
    renderApp(path)
    await screen.findByRole('heading', { level: 1, name: '今天在星原' })
    expect(actions()).not.toBeInTheDocument()
  })

  it('shows an error with 重试 when the day cannot load', async () => {
    setToday(tripDay(1))
    const { server } = await import('@/mocks/server')
    const { http } = await import('msw')
    const { api, apiError } = await import('@/mocks/http')
    server.use(http.get(api('/books/:bookId/days/:date'), () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('region', { name: '下一站' })).toBeInTheDocument()
  })
})

describe('今天 — 和你有关', () => {
  it("lists this book's reminders, each leading to its page", async () => {
    const train = db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    renderApp(path)
    const list = await screen.findByRole('region', { name: '和你有关' })
    const link = within(list).getByRole('link', {
      name: `「雾川到星原的特急」最晚 ${formatMonthDay(train?.due_date ?? '')} 要订`,
    })
    expect(link).toHaveAttribute('href', routes.bookings(SAMPLE.bookId))
    expect(within(list).getByRole('link', { name: '你的 AI 有改动等你确认' })).toHaveAttribute(
      'href',
      routes.activity(SAMPLE.bookId),
    )
  })

  it('asks for my yes when someone wants to delete the book', async () => {
    const book = db.books[0]
    if (book)
      book.pending_deletion = { requested_by_member_id: SAMPLE.members.he, requested_at: new Date().toISOString() }
    renderApp(path)
    const link = await screen.findByRole('link', { name: '小禾想删除这本书，等你同意' })
    expect(link).toHaveAttribute('href', routes.settings(SAMPLE.bookId))
  })

  it('shows nothing when there is nothing for me', async () => {
    db.bookings = db.bookings.filter((b) => b.assignee_member_id !== SAMPLE.members.me)
    db.changeSets = db.changeSets.filter((c) => c.status !== 'held')
    renderApp(path)
    await screen.findByRole('heading', { level: 1, name: /天出发/ })
    await screen.findByText('星原山庄 2 晚')
    expect(screen.queryByRole('region', { name: '和你有关' })).not.toBeInTheDocument()
  })
})
