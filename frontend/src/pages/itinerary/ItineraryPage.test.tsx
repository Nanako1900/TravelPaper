import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { formatDayLabel } from '@/lib/time'
import { patchDay } from '@/api/days'
import { db, daySummary } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { dbItem, startDate, tripDay } from '@/test/sampleData'
import { timelineTitles } from './testUtils'

const dayPath = (n: number) => routes.day(SAMPLE.bookId, tripDay(n))
const dayOf = (n: number) => daySummary(SAMPLE.bookId, tripDay(n))

describe('ItineraryPage — reading a day', () => {
  it('marks a period-only item listed after a later clock time, without reordering it', async () => {
    renderApp(dayPath(1))
    expect(await screen.findByText('中午的安排，实际在 18:00 之前')).toBeInTheDocument()
    expect(timelineTitles().at(-1)).toEqual(expect.stringContaining('雾川拉面'))
    expect(screen.getByRole('button', { name: '展开全文' })).toBeInTheDocument() // 泡温泉's five-paragraph note
  })

  it('shows a skeleton, then the day head, timeline, tags and check hints', async () => {
    renderApp(dayPath(0))
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')

    const d = formatDayLabel(startDate())
    // The day's head comes from the overview at once; the timeline after its own answer.
    expect(await screen.findByRole('heading', { level: 2, name: `${d} · 到雾川` })).toBeInTheDocument()
    await screen.findByRole('list', { name: /的安排$/ })
    expect(screen.getByText('雾川 · 住 河畔旅舍')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '这一天和定稿一样' })).toHaveAttribute(
      'href',
      routes.history(SAMPLE.bookId),
    )
    expect(timelineTitles()).toEqual([
      expect.stringContaining('到雾川站'),
      expect.stringContaining('入住河畔旅舍'),
      expect.stringContaining('老街散步'),
      expect.stringContaining('河边晚饭'),
    ])
    expect(screen.getByRole('button', { name: /到雾川站.*出站后走东口/ })).toBeInTheDocument()
    expect(await screen.findByText('待订 · 团团 负责')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /入住河畔旅舍.*已订/ })).toBeInTheDocument()
    expect(screen.getByText('最后一段回住处比较晚，确认一下末班车。')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '看这一天怎么走' })).toHaveAttribute(
      'href',
      routes.route(SAMPLE.bookId, startDate()),
    )
    // The pressed date in the strip is the one on screen.
    expect(screen.getByRole('button', { name: d })).toHaveAttribute('aria-pressed', 'true')
  })

  it('links the drift line when the day differs from the final version', async () => {
    renderApp(dayPath(1))
    expect(await screen.findByRole('link', { name: '这一天和定稿差 1 处' })).toHaveAttribute(
      'href',
      routes.compare(SAMPLE.bookId, { day: tripDay(1) }),
    )
  })

  it('shows each time kind: exact, range, period and none', async () => {
    const none = { ...dbItem('泡温泉'), time: { kind: 'none' as const } }
    db.items = db.items.map((i) => (i.id === none.id ? none : i))
    renderApp(dayPath(1))
    expect(await screen.findByRole('button', { name: /^上午 雾川博物馆/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^12:0013:00 市场午饭/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^14:30 竹林步道/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^ ?泡温泉/ })).toBeInTheDocument()
  })

  it('says who goes when it is not everyone, and marks highlights', async () => {
    renderApp(dayPath(3))
    expect(await screen.findByText('只有 阿树、团团 去')).toBeInTheDocument()
    renderApp(dayPath(1))
    expect(await screen.findAllByText('重点')).not.toHaveLength(0)
  })

  it('switches days from the date strip', async () => {
    const { user, router } = renderApp(dayPath(0))
    await screen.findByRole('heading', { level: 2, name: /到雾川/ })
    await user.click(screen.getByRole('button', { name: formatDayLabel(tripDay(2)) }))
    expect(await screen.findByRole('heading', { level: 2, name: /去星原/ })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(dayPath(2))
  })

  it('shows the empty state with both ways in', async () => {
    const date = tripDay(4)
    db.items = db.items.filter((i) => i.date !== date)
    const { user } = renderApp(dayPath(4))
    expect(await screen.findByText(/这一天还空着/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '让 AI 填' }))
    const sheet = await screen.findByRole('dialog', { name: '让 AI 填这一天' })
    expect(sheet).toHaveTextContent(`把 ${formatDayLabel(date)} 这一天的安排`)
    expect(within(sheet).getByRole('link', { name: '连接 AI' })).toHaveAttribute('href', routes.connectAi())
    await user.click(within(sheet).getByRole('button', { name: '关闭面板' }))
    const buttons = screen.getAllByRole('button', { name: '加一项' }) // the header's and the empty state's
    expect(buttons).toHaveLength(2)
    await user.click(buttons[1] as HTMLElement)
    expect(await screen.findByRole('dialog', { name: '加一项' })).toBeInTheDocument()
  })

  it('shows a Chinese error with 重试 and recovers', async () => {
    server.use(http.get('*/api/v1/books/:bookId/days/:date', () => apiError('internal'), { once: true }))
    const { user } = renderApp(dayPath(0))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    expect(alert).not.toHaveTextContent('internal')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { level: 2, name: /到雾川/ })).toBeInTheDocument()
  })

  it('sends a date outside the trip to the default day', async () => {
    const { router } = renderApp(routes.day(SAMPLE.bookId, '1999-01-01'))
    await screen.findByRole('heading', { level: 2, name: /到雾川/ })
    expect(router.state.location.pathname).toBe(dayPath(0))
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = renderApp(dayPath(0))
    await screen.findByRole('list', { name: /的安排$/ })
    expect(screen.queryByRole('button', { name: '加一项' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '改这一天' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /老街散步/ }))
    // The detail reads as usual, with no way to edit, add a voucher or record an expense.
    expect(await screen.findByRole('heading', { level: 1, name: '老街散步' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '编辑' })).not.toBeInTheDocument()
    expect(screen.queryByLabelText('选文件')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '记这一项的花费' })).not.toBeInTheDocument()
  })
})

describe('ItineraryPage — the day head', () => {
  it('edits the city and title with If-Match, then undoes it', async () => {
    const ifMatch: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'PATCH') ifMatch.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(dayPath(0))
    await screen.findByRole('heading', { level: 2, name: /到雾川/ })
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    const sheet = await screen.findByRole('dialog', { name: '改这一天' })
    const city = within(sheet).getByRole('textbox', { name: '城市' })
    await user.clear(city)
    await user.type(city, '雾川北')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    expect(await screen.findByText('雾川北 · 住 河畔旅舍')).toBeInTheDocument()
    expect(ifMatch).toEqual(['"0"'])
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('雾川 · 住 河畔旅舍')).toBeInTheDocument()
    server.events.removeAllListeners()
  })

  it('says so when the undo is skipped because the day changed since', async () => {
    const { user } = renderApp(dayPath(0))
    await screen.findByRole('heading', { level: 2, name: /到雾川/ })
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    const sheet = await screen.findByRole('dialog', { name: '改这一天' })
    const city = within(sheet).getByRole('textbox', { name: '城市' })
    await user.clear(city)
    await user.type(city, '雾川北')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    await screen.findByText('雾川北 · 住 河畔旅舍')
    // Someone edits the day again before 撤回 is pressed.
    await patchDay(SAMPLE.bookId, { ...dayOf(0), version: 1 }, { city: '雾川东' })
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('这期间有人又改过，没能撤回。')).toBeInTheDocument()
    expect(daySummary(SAMPLE.bookId, startDate()).city).toBe('雾川东')
  })

  it('shows the other version on a day conflict', async () => {
    const { user } = renderApp(dayPath(0))
    await screen.findByRole('heading', { level: 2, name: /到雾川/ })
    await user.click(screen.getByRole('button', { name: '改这一天' }))
    await waitFor(() => expect(screen.getByRole('dialog')).toBeInTheDocument())
    // 小禾 saved the day first. The answer carries the stored version (0), so
    // "还是用我的" then succeeds against the real mock.
    server.use(
      http.patch(
        '*/api/v1/books/:bookId/days/:date',
        () =>
          apiError('version_conflict', {
            current: {
              date: startDate(),
              city: '雾川南',
              title: '到雾川',
              version: 0,
              updated_by_member_id: SAMPLE.members.he,
              stay_item_id: null,
              stay_title: '河畔旅舍',
              drift: 0,
              photo_id: null,
            },
          }),
        { once: true },
      ),
    )
    const sheet = screen.getByRole('dialog', { name: '改这一天' })
    await user.type(within(sheet).getByRole('textbox', { name: '这一天叫什么' }), '！')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('雾川南 · 到雾川')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })
})
