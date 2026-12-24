import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { navigateUrl } from '@/lib/maps'
import { formatDayLabel, formatMonthDay } from '@/lib/time'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { dbItem, tripDay } from '@/test/sampleData'
import { renderApp } from '@/test/render'

/** An element whose whole text matches, and none of whose children does (text split by <Money>). */
const byFullText = (re: RegExp) =>
  screen.getByText((_, el) => {
    if (!el || !re.test(el.textContent ?? '')) return false
    return Array.from(el.children).every((c) => !re.test(c.textContent ?? ''))
  })

const routePath = (n: number) => routes.route(SAMPLE.bookId, tripDay(n))

const legBetween = (from: string, to: string) =>
  db.legs.find((l) => l.from_item_id === dbItem(from).id && l.to_item_id === (to ? dbItem(to).id : null))

describe('RoutePage — reading', () => {
  it('shows stops, legs, 导航 and the whole-day link', async () => {
    renderApp(routePath(0))
    expect(await screen.findByRole('heading', { level: 1, name: formatDayLabel(tripDay(0)) })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '返回' })).toHaveAttribute('href', routes.day(SAMPLE.bookId, tripDay(0)))

    expect(await screen.findByRole('article', { name: '老街散步' })).toBeInTheDocument()
    expect(screen.getByText('雾川 · 当晚住 河畔旅舍')).toBeInTheDocument()
    expect(screen.getByText('沿河往北')).toBeInTheDocument()
    expect(screen.getAllByText('步行 · 约 10 分钟')).toHaveLength(1)
    // The fixture's stored leg links lack both ends, so they are rebuilt from the
    // places; a leg whose start has no place gets no link at all.
    const legs = screen.getAllByRole('link', { name: '看这一段' })
    expect(legs).toHaveLength(2)
    const first = new URL(legs[0]?.getAttribute('href') ?? '').searchParams
    expect(first.get('origin')).toBe('河畔旅舍 雾川市河畔町 2-8')
    expect(first.get('destination')).toBe('雾川老街')
    expect(first.get('travelmode')).toBe('walking')

    const nav = screen.getByRole('link', { name: '导航到 雾川老街' })
    expect(nav).toHaveAttribute('href', navigateUrl({ name: '雾川老街', address: null }))
    expect(nav).toHaveAttribute('target', '_blank')
    expect(nav).toHaveAttribute('rel', 'noopener noreferrer')
    expect(new URL(nav.getAttribute('href') ?? '').searchParams.get('travelmode')).toBe('transit')

    const whole = new URL(screen.getByRole('link', { name: '在地图上看这一天' }).getAttribute('href') ?? '')
    expect(whole.searchParams.get('origin')).toBe('河畔旅舍 雾川市河畔町 2-8')
    expect(whole.searchParams.get('destination')).toBe('河边食堂')
    expect(whole.searchParams.has('travelmode')).toBe(false)
  })

  it('shows check-in and check-out for a stay', async () => {
    renderApp(routePath(0))
    const stay = await screen.findByRole('article', { name: '入住河畔旅舍' })
    expect(stay).toHaveTextContent(`入住 ${formatMonthDay(tripDay(0))} 15:00 起`)
    expect(stay).toHaveTextContent(`退房 ${formatMonthDay(tripDay(2))} 11:00 前`)
    expect(within(stay).getByRole('link', { name: '导航到 河畔旅舍' })).toBeInTheDocument()
  })

  it('starts from where you slept and shows a per-person leg cost', async () => {
    renderApp(routePath(2))
    expect(await screen.findByText('从住处出发')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '加一段怎么走：河畔旅舍 → 退房，寄存行李' })).toBeInTheDocument()
    expect(byFullText(/^巴士 · 约 35 分钟 · JP¥600$/)).toBeInTheDocument()
    expect(screen.getByRole('group', { name: '雾川 → 星原 特急 → 入住星原山庄' })).toHaveTextContent('每人')
  })

  it('writes yen as plain ¥ in a book that does not also use yuan (ui.md 金额)', async () => {
    const book = db.books[0]
    if (book) book.settle_currency = 'JPY'
    renderApp(routePath(2))
    expect(await screen.findByRole('article', { name: '雾川 → 星原 特急' })).toHaveTextContent('每人 ¥4,800')
    expect(byFullText(/^巴士 · 约 35 分钟 · ¥600$/)).toBeInTheDocument()
  })

  it('shows the empty state for a day with nothing in it', async () => {
    db.items = db.items.filter((i) => i.date !== tripDay(4))
    renderApp(routePath(4))
    expect(await screen.findByText('这一天还没有安排，也就没有路要走。')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '在地图上看这一天' })).not.toBeInTheDocument()
  })

  it('shows a Chinese error with 重试 and recovers', async () => {
    server.use(http.get('*/api/v1/books/:bookId/days/:date', () => apiError('internal'), { once: true }))
    const { user } = renderApp(routePath(0))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('article', { name: '老街散步' })).toBeInTheDocument()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(routePath(2))
    await screen.findByRole('article', { name: '雾川 → 星原 特急' })
    expect(screen.queryByRole('button', { name: /改这一段|加一段怎么走|标为已订/ })).not.toBeInTheDocument()
  })
})

describe('RoutePage — map links', () => {
  it.each([0, 1, 2, 3, 4])('never renders an incomplete Google Maps link (day %i)', async (n) => {
    renderApp(routePath(n))
    await screen.findAllByRole('article')
    const links = screen
      .queryAllByRole('link')
      .map((a) => ({ name: a.textContent, href: a.getAttribute('href') ?? '' }))
      .filter((l) => l.href.includes('google.com/maps'))
    for (const { name, href } of links) {
      const url = new URL(href)
      if (url.pathname.startsWith('/maps/search')) expect(url.searchParams.get('query'), href).toBeTruthy()
      if (url.pathname.startsWith('/maps/dir')) expect(url.searchParams.get('destination'), href).toBeTruthy()
      if (name === '看这一段') expect(url.searchParams.get('origin'), href).toBeTruthy()
    }
  })
})

describe('RoutePage — long-distance tickets', () => {
  it('shows the ticket and marks it booked, with undo', async () => {
    const { user } = renderApp(routePath(2))
    const card = await screen.findByRole('article', { name: '雾川 → 星原 特急' })
    expect(card).toHaveTextContent('雾川 → 星原')
    expect(card).toHaveTextContent('特急 星风 3 号')
    expect(card).toHaveTextContent('11:12 出发，13:20 到')
    expect(card).toHaveTextContent('3 人')
    expect(card).toHaveTextContent('指定席')
    expect(card).toHaveTextContent('每人 JP¥4,800')
    expect(await within(card).findByText('你 负责')).toBeInTheDocument()
    expect(within(card).getByText('待订')).toBeInTheDocument()
    // No booking rule on this one: no official site to send you to.
    expect(within(card).queryByRole('link', { name: /订票/ })).not.toBeInTheDocument()

    await user.click(within(card).getByRole('button', { name: '标为已订' }))
    expect(await within(card).findByText('已订')).toBeInTheDocument()
    expect(screen.getByText('已标为已订')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await within(card).findByText('待订')).toBeInTheDocument()
  })

  it('shows the other version when someone changed the booking first', async () => {
    const { user } = renderApp(routePath(2))
    const card = await screen.findByRole('article', { name: '雾川 → 星原 特急' })
    await within(card).findByText('你 负责')
    const booking = db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    if (booking) Object.assign(booking, { assignee_member_id: SAMPLE.members.he, version: 2 })
    await user.click(within(card).getByRole('button', { name: '标为已订' }))

    const alert = await within(card).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('待订 · 小禾 负责')
    expect(within(card).queryByRole('button', { name: '标为已订' })).not.toBeInTheDocument()
    await user.click(within(alert).getByRole('button', { name: '还是标为已订' }))
    expect(await within(card).findByText('已订')).toBeInTheDocument()
    expect(within(card).queryByRole('alert')).not.toBeInTheDocument()
  })

  it('can keep the other version of the booking', async () => {
    const { user } = renderApp(routePath(2))
    const card = await screen.findByRole('article', { name: '雾川 → 星原 特急' })
    await within(card).findByText('你 负责')
    const booking = db.bookings.find((b) => b.id === SAMPLE.bookings.train)
    if (booking) Object.assign(booking, { assignee_member_id: SAMPLE.members.he, version: 2 })
    await user.click(within(card).getByRole('button', { name: '标为已订' }))
    await user.click(within(await within(card).findByRole('alert')).getByRole('button', { name: '用对方的' }))
    expect(within(card).queryByRole('alert')).not.toBeInTheDocument()
    expect(within(card).getByText('小禾 负责')).toBeInTheDocument()
    expect(db.bookings.find((b) => b.id === SAMPLE.bookings.train)?.status).toBe('todo')
  })

  it('links to the official booking site for a known rule', async () => {
    const train = dbItem('雾川 → 星原 特急')
    if (train.transport) train.transport.booking_rule = 'jp.smartex'
    renderApp(routePath(2))
    const card = await screen.findByRole('article', { name: '雾川 → 星原 特急' })
    expect(within(card).getByRole('link', { name: '去 smartEX 订票' })).toHaveAttribute('href', 'https://smart-ex.jp/')
    expect(card).toHaveTextContent(`照着填：${formatMonthDay(tripDay(2))} · 雾川 → 星原 · 3 人 · 指定席`)
  })
})

describe('RoutePage — editing legs', () => {
  it('adds a leg back to the stay with PUT, then undoes it', async () => {
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '加一段怎么走：河边晚饭 → 河畔旅舍' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    await user.selectOptions(within(sheet).getByRole('combobox', { name: '方式' }), '出租车')
    await user.type(within(sheet).getByRole('textbox', { name: '大约几分钟' }), '15')
    await user.type(within(sheet).getByRole('textbox', { name: '多少钱（JPY）' }), '1200')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    await screen.findByText(/^出租车 · 约 15 分钟/)
    expect(byFullText(/^出租车 · 约 15 分钟 · JP¥1,200$/)).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const leg = legBetween('河边晚饭', '')
    expect(leg).toMatchObject({
      mode: 'taxi',
      minutes: 15,
      cost: { amount: 1200, currency: 'JPY' },
      cost_per_person: false,
    })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(screen.queryByText(/出租车 · 约 15 分钟/)).not.toBeInTheDocument())
    expect(legBetween('河边晚饭', '')).toBeUndefined()
  })

  it('saves the line of a ride in one of the general modes', async () => {
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '加一段怎么走：河边晚饭 → 河畔旅舍' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    await user.selectOptions(within(sheet).getByRole('combobox', { name: '方式' }), '有轨电车')
    await user.type(within(sheet).getByRole('textbox', { name: '线路或车次' }), '河岸线')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    await screen.findByText(/^有轨电车 · 河岸线/)
    expect(legBetween('河边晚饭', '')).toMatchObject({ mode: 'tram', line: '河岸线' })
  })

  it('edits an existing leg with If-Match', async () => {
    const seen: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'PUT') seen.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '改这一段：到雾川站 → 入住河畔旅舍' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    const minutes = within(sheet).getByRole('textbox', { name: '大约几分钟' })
    expect(minutes).toHaveValue('10')
    await user.clear(minutes)
    await user.type(minutes, '12')
    await user.click(within(sheet).getByRole('radio', { name: '每人' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('步行 · 约 12 分钟')).toBeInTheDocument()
    expect(seen).toEqual(['"1"'])
    server.events.removeAllListeners()
  })

  it('rejects a malformed amount in Chinese', async () => {
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '改这一段：到雾川站 → 入住河畔旅舍' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    await user.type(within(sheet).getByRole('textbox', { name: '多少钱（JPY）' }), '12.5')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('填一个金额，例如 230 或 12.50')).toBeInTheDocument()
    expect(legBetween('到雾川站', '入住河畔旅舍')?.version).toBe(1)
  })

  it('deletes a leg and brings it back', async () => {
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '改这一段：老街散步 → 河边晚饭' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    await user.click(within(sheet).getByRole('button', { name: '删掉这一段' }))
    expect(await screen.findByRole('button', { name: '加一段怎么走：老街散步 → 河边晚饭' })).toBeInTheDocument()
    expect(screen.getByText('已删掉')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('button', { name: '改这一段：老街散步 → 河边晚饭' })).toBeInTheDocument()
  })

  it('shows the other version on a leg conflict and can keep mine', async () => {
    const { user } = renderApp(routePath(0))
    await user.click(await screen.findByRole('button', { name: '改这一段：到雾川站 → 入住河畔旅舍' }))
    const sheet = await screen.findByRole('dialog', { name: '这一段怎么走' })
    const leg = legBetween('到雾川站', '入住河畔旅舍')
    if (leg) Object.assign(leg, { mode: 'bus', minutes: 20, version: 2, updated_by_member_id: SAMPLE.members.he })
    await user.type(within(sheet).getByRole('textbox', { name: '备注' }), '走东口')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('巴士 · 约 20 分钟')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    expect(await screen.findByText('走东口')).toBeInTheDocument()
    // Only my note is written; their mode and minutes stay.
    expect(legBetween('到雾川站', '入住河畔旅舍')).toMatchObject({
      mode: 'bus',
      minutes: 20,
      note: '走东口',
      version: 3,
    })
  })
})
