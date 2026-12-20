import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, storedAttachment, useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'
import { setViewport } from '@/test/viewport'
import { formatDayLabel } from '@/lib/time'

const B = SAMPLE.bookId
const itemPath = (title: string, q: { edit?: boolean } = {}) => {
  const item = dbItem(title)
  return routes.item(B, item.date, item.id, q)
}

/** The value next to a label in one of the detail's fact lists. */
function fact(label: string): HTMLElement {
  const term = screen.getByText(label, { selector: 'dt' })
  return term.nextElementSibling as HTMLElement
}

describe('item detail — what a row opens', () => {
  it('opens the detail from the timeline as its own page, with a way back to the day', async () => {
    const { user, router } = renderApp(routes.day(B, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /老街散步/ }))
    expect(await screen.findByRole('heading', { level: 1, name: '老街散步' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(itemPath('老街散步'))
    // No editor until 编辑.
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: '做什么' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: '返回这一天' })).toHaveAttribute('href', routes.day(B, tripDay(0)))
  })

  it('sends links from before the detail (?item=<id>) to the detail', async () => {
    const item = dbItem('河边晚饭')
    const { router } = renderApp(`${routes.day(B, item.date)}?item=${item.id}`)
    expect(await screen.findByRole('heading', { level: 1, name: '河边晚饭' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(itemPath('河边晚饭'))
    expect(router.state.location.search).toBe('')
  })

  it('opens straight on the detail (a reload), and sends an item no longer on that day to the day', async () => {
    renderApp(itemPath('泡温泉'))
    expect(await screen.findByRole('heading', { level: 1, name: '泡温泉' })).toBeInTheDocument()
    const { router } = renderApp(routes.item(B, tripDay(0), dbItem('泡温泉').id))
    await waitFor(() => expect(router.state.location.pathname).toBe(routes.day(B, tripDay(0))))
  })

  it('opens the editor only from 编辑, and keeps it across a reload with ?edit=1', async () => {
    const { user, router } = renderApp(itemPath('老街散步'))
    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const sheet = await screen.findByRole('dialog', { name: '改这一条' })
    expect(within(sheet).getByRole('textbox', { name: '做什么' })).toHaveValue('老街散步')
    expect(router.state.location.search).toBe('?edit=1')
    await user.click(within(sheet).getByRole('button', { name: '关闭面板' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(router.state.location.search).toBe('')

    renderApp(itemPath('老街散步', { edit: true }))
    expect(await screen.findByRole('dialog', { name: '改这一条' })).toBeInTheDocument()
  })

  it('still creates a new item straight in the editor', async () => {
    const { user } = renderApp(routes.day(B, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: '加一项' }))
    expect(await screen.findByRole('dialog', { name: '加一项' })).toBeInTheDocument()
  })
})

describe('item detail — by type', () => {
  it('a stay: pictures, place with address and map, the stay, its booking, vouchers, note, links and the way on', async () => {
    const { user } = renderApp(itemPath('入住河畔旅舍'))
    const detail = await screen.findByRole('article', { name: '入住河畔旅舍 的详情' })
    const photos = within(detail).getByRole('region', { name: '配图' })
    expect(await within(photos).findAllByRole('button', { name: /^看大图/ })).toHaveLength(2)
    expect(within(photos).getByText('1 / 2')).toBeInTheDocument()
    expect(within(detail).getByText('住')).toBeInTheDocument()
    expect(within(detail).getByText('已订')).toBeInTheDocument()
    expect(within(detail).getByText(`${formatDayLabel(tripDay(0))} · 15:30`)).toBeInTheDocument()

    const map = within(detail).getByRole('link', { name: '在地图中打开' })
    expect(map).toHaveAttribute('href', dbItem('入住河畔旅舍').place?.maps_url)
    expect(map).toHaveAttribute('target', '_blank')
    expect(within(detail).getByText('雾川市河畔町 2-8')).toBeInTheDocument()
    await user.click(within(detail).getByRole('button', { name: '复制地址' }))
    expect(await navigator.clipboard.readText()).toBe('雾川市河畔町 2-8')
    expect(await within(detail).findByText('已复制', { selector: 'button' })).toBeInTheDocument()

    expect(fact('入住')).toHaveTextContent(`${formatDayLabel(tripDay(0))} 15:00 起`)
    expect(fact('退房')).toHaveTextContent(`${formatDayLabel(tripDay(2))} 11:00 前`)
    expect(fact('房型')).toHaveTextContent('三人间 · 3 人')
    expect(fact('确认号')).toHaveTextContent('RS-2048')
    expect(await screen.findByText('SAMPLE-0001')).toBeInTheDocument()
    expect(fact('已付')).toHaveTextContent('36,000')
    expect(within(detail).getByRole('link', { name: '在预订清单里看' })).toHaveAttribute('href', routes.bookings(B))

    const vouchers = within(detail).getByRole('region', { name: '凭证' })
    expect(await within(vouchers).findByRole('button', { name: '看 河畔旅舍订单.png' })).toBeInTheDocument()
    // The note keeps its paragraphs.
    expect(within(detail).getByText(/前台在二楼/).textContent).toContain('\n\n晚上 22:00')
    expect(within(detail).getByRole('link', { name: '旅舍主页' })).toHaveAttribute(
      'href',
      'https://example.org/riverside-inn',
    )
    expect(within(detail).getByText('去 老街散步')).toBeInTheDocument()
    expect(within(detail).getByText('步行 · 约 15 分钟')).toBeInTheDocument()
    expect(within(detail).getByText('沿河往北')).toBeInTheDocument()
  })

  it('an activity with its ticket: 看凭证 opens the ticket at once, a picture opens full screen', async () => {
    const { user } = renderApp(itemPath('雾川博物馆'))
    const detail = await screen.findByRole('article', { name: '雾川博物馆 的详情' })
    expect(within(detail).getByText('玩')).toBeInTheDocument()
    expect(within(detail).getByText('重点')).toBeInTheDocument()
    expect(within(detail).getByText(`${formatDayLabel(tripDay(1))} · 上午`)).toBeInTheDocument()
    const vouchers = within(detail).getByRole('region', { name: '凭证' })
    expect(await within(vouchers).findByRole('button', { name: '看 博物馆门票.png' })).toBeInTheDocument()

    await user.click(within(detail).getByRole('button', { name: '看凭证' }))
    const viewer = await screen.findByRole('dialog', { name: '看大图' })
    expect(viewer).toHaveTextContent('博物馆门票.png')
    await user.click(within(viewer).getByRole('button', { name: '关闭' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    await user.click(await within(detail).findByRole('button', { name: '看大图' }))
    expect(await screen.findByRole('dialog', { name: '看大图' })).toHaveTextContent('museum-hall.svg')
  })

  it('a train: from and to, service, times, seats, people, fare, booking to do and its PDF ticket', async () => {
    renderApp(itemPath('雾川 → 星原 特急'))
    const detail = await screen.findByRole('article', { name: '雾川 → 星原 特急 的详情' })
    expect(within(detail).getByText('雾川 → 星原')).toBeInTheDocument()
    expect(fact('班次')).toHaveTextContent('特急 星风 3 号')
    expect(fact('出发')).toHaveTextContent('11:12')
    expect(fact('到达')).toHaveTextContent('13:20')
    expect(fact('座席')).toHaveTextContent('指定席')
    expect(fact('人数')).toHaveTextContent('3 人')
    expect(fact('票价')).toHaveTextContent(/每人.*4,800/)
    expect(await screen.findByText('负责')).toBeInTheDocument()
    expect(fact('负责')).toHaveTextContent('你')
    expect(fact('截止')).toBeInTheDocument()
    expect(within(detail).getByText('待订 · 你负责')).toBeInTheDocument()
    expect(await within(detail).findByRole('button', { name: '打开 特急车票.pdf' })).toBeInTheDocument()
    // No place: no map button, no place block.
    expect(within(detail).queryByRole('link', { name: '在地图中打开' })).not.toBeInTheDocument()
    expect(within(detail).queryByRole('heading', { name: '地点' })).not.toBeInTheDocument()
    expect(within(detail).getByText('去 入住星原山庄')).toBeInTheDocument()
  })

  it('an item with little in it reads as a whole: no empty blocks, no 未填写', async () => {
    renderApp(itemPath('看星星'))
    const detail = await screen.findByRole('article', { name: '看星星 的详情' })
    expect(within(detail).getByText('带件厚外套')).toBeInTheDocument()
    for (const heading of ['地点', '住宿', '交通', '预订', '链接', '预估花费', '接下来'])
      expect(within(detail).queryByRole('heading', { name: heading })).not.toBeInTheDocument()
    expect(within(detail).queryByRole('region', { name: '配图' })).not.toBeInTheDocument()
    expect(within(detail).queryByRole('button', { name: /看凭证/ })).not.toBeInTheDocument()
    expect(detail).not.toHaveTextContent(/未填写|还没/)
    // Only the way to add a voucher.
    expect(within(detail).getByRole('region', { name: '凭证' })).toHaveTextContent('订单截图、门票截图、PDF')
  })

  it('shows the estimate in the book’s money format, per person when it is', async () => {
    db.items = db.items.map((i) =>
      i.title === '看星星'
        ? { ...i, estimate: { min: 1000, max: 1500, currency: 'JPY' }, estimate_per_person: true }
        : i,
    )
    renderApp(itemPath('看星星'))
    const detail = await screen.findByRole('article', { name: '看星星 的详情' })
    expect(within(detail).getByRole('heading', { name: '预估花费' })).toBeInTheDocument()
    expect(within(detail).getByText(/1,000/).closest('p')).toHaveTextContent(/1,500.*每人/)
  })
})

describe('item detail — adding a voucher', () => {
  useFetchUploads()

  it('adds a ticket screenshot to the booking from the detail', async () => {
    const { user } = renderApp(itemPath('入住河畔旅舍'))
    const vouchers = await screen.findByRole('region', { name: '凭证' })
    await user.upload(within(vouchers).getByLabelText('选文件'), pngFile('入住二维码.png'))
    expect(await within(vouchers).findByRole('button', { name: '看 入住二维码.png' })).toBeInTheDocument()
    const added = db.attachments.find((a) => a.filename === '入住二维码.png')
    expect(storedAttachment(added?.id ?? '')?.target).toEqual({ type: 'booking', id: SAMPLE.bookings.hotelA })
    expect(storedAttachment(added?.id ?? '')?.role).toBe('voucher')
  })
})

describe('item detail — wide screens', () => {
  it('shows the detail in the right column, 编辑 there, and keeps the day beside it', async () => {
    setViewport(1280)
    const { user, router } = renderApp(itemPath('入住河畔旅舍'))
    const panel = await screen.findByRole('complementary', { name: '入住河畔旅舍' })
    expect(within(panel).getByRole('heading', { level: 2, name: '入住河畔旅舍' })).toBeInTheDocument()
    expect(screen.getByRole('list', { name: /的安排$/ })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /老街散步/ }))
    expect(await screen.findByRole('complementary', { name: '老街散步' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(itemPath('老街散步'))
    await user.click(screen.getByRole('button', { name: '编辑 老街散步' }))
    const editor = await screen.findByRole('complementary', { name: '改这一条' })
    await user.click(within(editor).getByRole('button', { name: '返回详情' }))
    expect(await screen.findByRole('complementary', { name: '老街散步' })).toBeInTheDocument()
  })
})
