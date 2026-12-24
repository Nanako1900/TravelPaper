import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Book } from '@/api/types'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { seedPayee } from '@/mocks/fixtures/payee'
import { SAMPLE, TIMEZONE } from '@/mocks/fixtures/sampleTrip'
import { balanceSummary } from '@/mocks/ledger'
import { addDays, formatDayLabel, formatMonthDay, todayIn } from '@/lib/time'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { setToday } from '@/test/today'

const path = routes.today(SAMPLE.bookId)
const LAST = 4

const actions = () => screen.queryByRole('group', { name: '路上随手记' })
/** The trip buttons load in their own chunk: wait for them. */
const foundActions = () => screen.findByRole('group', { name: '路上随手记' })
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

    expect(await foundActions()).toBeInTheDocument()
  })

  it('opens an item’s detail from today’s plan and from 下一站', async () => {
    setToday(tripDay(0), '16:00')
    const { user, router } = renderApp(path)
    const plan = await screen.findByRole('region', { name: '今天的安排' })
    await user.click(within(plan).getByRole('button', { name: /河边晚饭/ }))
    expect(await screen.findByRole('heading', { level: 1, name: '河边晚饭' })).toBeInTheDocument()
    const dinner = db.items.find((i) => i.title === '河边晚饭')
    expect(router.state.location.pathname).toBe(routes.item(SAMPLE.bookId, tripDay(0), dinner?.id ?? ''))

    await router.navigate(path)
    const next = await screen.findByRole('region', { name: '下一站' })
    await user.click(within(next).getByRole('button', { name: /老街散步/ }))
    expect(await screen.findByRole('heading', { level: 1, name: '老街散步' })).toBeInTheDocument()
  })

  it("opens 记一笔 with today's date from the fixed buttons, on other book pages too", async () => {
    setToday(tripDay(1), '12:30')
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByRole('heading', { level: 1, name: '预订清单' })
    await user.click(
      within(await screen.findByRole('group', { name: '路上随手记' })).getByRole('button', { name: '记一笔' }),
    )
    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(within(sheet).getByLabelText('金额')).toHaveFocus()
    await user.click(within(sheet).getByRole('button', { name: '更多' }))
    expect(within(sheet).getByLabelText('日期')).toHaveValue(tripDay(1))
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  describe('拍一张 puts the picture into my 待整理', () => {
    useFetchUploads()

    it('uploads without a target, shows a 撤回 toast and counts it on the inbox card', async () => {
      setToday(tripDay(0), '16:00')
      const before = db.attachments.length
      const { user } = renderApp(path)
      await screen.findByRole('heading', { level: 1, name: '今天在雾川' })
      await user.upload(within(await foundActions()).getByLabelText('拍一张'), pngFile('路边.png'))
      expect(await screen.findByText('放进待整理了')).toBeInTheDocument()
      const added = db.attachments.slice(before)
      expect(added).toHaveLength(1)
      expect(added[0]).toMatchObject({ role: 'inbox', target: null, uploaded_by_member_id: SAMPLE.members.me })
      expect(screen.queryByRole('dialog', { name: '记一笔' })).not.toBeInTheDocument()
    })

    it('refuses a file that is not a picture and says why, next to the buttons', async () => {
      setToday(tripDay(0), '16:00')
      const before = db.attachments.length
      const { user } = renderApp(path)
      await screen.findByRole('heading', { level: 1, name: '今天在雾川' })
      const input = within(await foundActions()).getByLabelText('拍一张')
      fireEvent.change(input, { target: { files: [new File(['x'], '说明.txt', { type: 'text/plain' })] } })
      expect(await screen.findByRole('alert')).toHaveTextContent('说明.txt 不是图片或 PDF，传不了。')
      await user.click(screen.getByRole('button', { name: '不传 说明.txt 了' }))
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      expect(db.attachments).toHaveLength(before)
    })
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
    expect(await foundActions()).toBeInTheDocument()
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
    const refunds = within(region('退税'))
    expect(refunds.getByRole('row', { name: '我的 CN¥97.00 CN¥20.37' })).toBeInTheDocument()
    expect(refunds.getByRole('row', { name: '共同的 CN¥72.75 CN¥20.37' })).toBeInTheDocument()
    expect(within(region('这趟的旅书')).getByRole('link', { name: '翻开旅书' })).toHaveAttribute(
      'href',
      routes.book(SAMPLE.bookId),
    )
    expect(actions()).not.toBeInTheDocument()
    // The reminder for the transfer is listed too, worded by lib/attention.
    expect(await screen.findByRole('link', { name: '小禾说已经转给你了，等你确认收到' })).toBeInTheDocument()
  })

  it('after the trip, a refund that could only be counted still keeps it from being all clear', async () => {
    const book = db.books[0] as Book
    const zero = { amount: 0, currency: 'CNY' }
    const none = { in_transit: zero, below_threshold: zero, missing_rate_count: 0, unknown_threshold_count: 0 }
    const { server } = await import('@/mocks/server')
    const { http, HttpResponse } = await import('msw')
    const { api } = await import('@/mocks/http')
    let mine = { ...none, missing_rate_count: 2 }
    // Every expense converts, so the page takes the server's word that the book is settled.
    db.expenses = db.expenses.filter((e) => e.amount.currency !== 'USD')
    server.use(
      http.get(api('/books/:bookId/balances'), () =>
        HttpResponse.json({
          ...balanceSummary(book),
          settled: true,
          pending_refunds: zero,
          refund_summary: { mine, shared: none },
        }),
      ),
    )
    setToday(tripDay(LAST + 1))
    const { unmount } = renderApp(path)
    expect(await screen.findByText('还没有汇率，没算进来：我的 2 笔。')).toBeInTheDocument()
    expect(screen.queryByText('账都结清了，退税也都到了。')).not.toBeInTheDocument()
    unmount()

    mine = none
    renderApp(path)
    expect(await screen.findByText('账都结清了，退税也都到了。')).toBeInTheDocument()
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
    if (train) train.due_date = addDays(todayIn(TIMEZONE), 3)
    renderApp(path)
    const list = await screen.findByRole('region', { name: '和你有关' })
    const link = within(list).getByRole('link', {
      name: `「雾川到星原的特急」最晚 ${formatMonthDay(train?.due_date ?? '')} 要订`,
    })
    expect(link).toHaveAttribute('href', routes.bookings(SAMPLE.bookId))
    // A held group opens 动态 at the held groups.
    expect(within(list).getByRole('link', { name: '你的 AI 有改动等你确认' })).toHaveAttribute(
      'href',
      `${routes.activity(SAMPLE.bookId)}#held`,
    )
  })

  it('tells the payer their money arrived, and leads to 账本', async () => {
    seedPayee()
    renderApp(path)
    const list = within(await screen.findByRole('region', { name: '和你有关' }))
    expect(list.getByRole('link', { name: '阿树确认收到了你转的钱' })).toHaveAttribute(
      'href',
      routes.ledger(SAMPLE.bookId),
    )
    // 团团 has not logged in, so the overdue booking goes to everyone; one nobody claimed does too.
    expect(list.getByRole('link', { name: /^「河边食堂订位」.*已经过期了，原来指给团团，现在没人接手$/ })).toBeVisible()
    expect(list.getByRole('link', { name: /^「星原山庄 2 晚」最晚 .* 要订，还没人认领$/ })).toBeVisible()
  })

  it('leaves out a kind of reminder it does not know: no empty line, and no empty card', async () => {
    const { server } = await import('@/mocks/server')
    const { http, HttpResponse } = await import('msw')
    const { api } = await import('@/mocks/http')
    const later = {
      kind: 'something_new',
      target: { book_id: SAMPLE.bookId, type: 'something', id: 'x' },
      subject: null,
      date: null,
      actor_member_id: null,
    }
    const known = { ...later, kind: 'final_set', target: { ...later.target, type: 'snapshot' } }
    let items: object[] = [later, known]
    server.use(http.get(api('/me/attention'), () => HttpResponse.json({ items, next_cursor: null })))
    const { unmount } = renderApp(path)
    const list = await screen.findByRole('region', { name: '和你有关' })
    expect(within(list).getAllByRole('listitem')).toHaveLength(1)
    expect(within(list).getByRole('link', { name: '有人定了稿' })).toBeInTheDocument()
    unmount()

    items = [later]
    renderApp(path)
    await screen.findByText('星原山庄 2 晚')
    expect(screen.queryByRole('region', { name: '和你有关' })).not.toBeInTheDocument()
  })

  it('reminds of a choice due soon, and opens that item on its day', async () => {
    const stay = db.items.find((i) => i.undecided)
    if (!stay?.decide_by) throw new Error('fixture undecided stay')
    const { user } = renderApp(path)
    const list = await screen.findByRole('region', { name: '和你有关' })
    const link = within(list).getByRole('link', {
      name: `「最后一晚住哪」还没定下选哪个，最晚 ${formatMonthDay(stay.decide_by)} 要定`,
    })
    expect(link).toHaveAttribute('href', routes.itemById(SAMPLE.bookId, stay.id))
    await user.click(link)
    expect(await screen.findByRole('heading', { level: 1, name: '最后一晚住哪' })).toBeInTheDocument()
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
    for (const b of db.bookings) b.due_date = null
    db.changeSets = db.changeSets.filter((c) => c.status !== 'held')
    for (const i of db.items) if (i.undecided) i.decide_by = null
    renderApp(path)
    await screen.findByRole('heading', { level: 1, name: /天出发/ })
    await screen.findByText('星原山庄 2 晚')
    expect(screen.queryByRole('region', { name: '和你有关' })).not.toBeInTheDocument()
  })
})
