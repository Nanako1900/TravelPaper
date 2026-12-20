import { screen, waitFor, within } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_HISTORY } from '@/mocks/fixtures/sampleHistory'
import { bookSnapshots, viewSnapshot } from '@/mocks/history'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'
import { setViewport } from '@/test/viewport'
import { formatDayLabel } from '@/lib/time'
import { tripDay } from '@/test/sampleData'
import { diffRow, version } from './testUtils'

const path = routes.history(SAMPLE.bookId)
const compareRegion = () => screen.getByRole('region', { name: '对比' })

describe('HistoryPage — reading', () => {
  it('shows a skeleton, then the 定稿 banner with how much changed since, and how much by AI', async () => {
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(await screen.findByRole('heading', { level: 1, name: '历史' })).toBeInTheDocument()
    await waitForPage()
    const banner = screen.getByRole('region', { name: '和定稿相比' })
    expect(within(banner).getByText(/^小禾定稿于 \d+\/\d+$/)).toBeInTheDocument()
    expect(within(banner).getByText('之后改了 6 处，其中 5 处经 AI')).toBeInTheDocument()
    expect(within(banner).getByRole('button', { name: '看改了什么' })).toBeInTheDocument()
    expect(within(banner).getByRole('button', { name: '只看 AI 改的' })).toBeInTheDocument()
  })

  it('compares the 定稿 with now by default, by day, with who changed what and 经 AI in words', async () => {
    renderApp(path)
    expect(await screen.findByText('一共 6 处，其中 5 处经 AI')).toBeInTheDocument()
    expect(screen.getByText('行程 新增 2 · 修改 4')).toBeInTheDocument()
    expect(screen.getByLabelText('从这一版')).toHaveDisplayValue('出发前定稿（定稿）')
    expect(screen.getByLabelText('到')).toHaveDisplayValue('现在')

    const day1 = within(compareRegion()).getByRole('region', { name: `${formatDayLabel(tripDay(1))} · 雾川一日` })
    expect(within(day1).getByText('竹林步道')).toBeInTheDocument()
    expect(within(day1).getByText('时间：14:00 → 14:30')).toBeInTheDocument()
    // Who and when, from the change set behind it (openapi Compare.change_sets).
    expect(within(day1).getByText(/^你 · \d+\/\d+ \d{2}:\d{2}$/)).toBeInTheDocument()

    const day2 = within(compareRegion()).getByRole('region', { name: `${formatDayLabel(tripDay(2))} · 去星原` })
    expect(within(day2).getAllByText('+ 新增')).toHaveLength(2)
    expect(within(day2).getAllByText('~ 修改')).toHaveLength(3)
    expect(within(day2).getAllByText(/^小禾的 AI（Claude） · \d+\/\d+ \d{2}:\d{2} · 经 AI$/)).toHaveLength(5)
    expect(within(diffRow('退房，寄存行李')).getByText('时间：10:30 → 10:00')).toBeInTheDocument()
  })

  it('groups the differences by the change set behind each, with who made it', async () => {
    renderApp(path)
    const groups = (await screen.findByRole('heading', { name: '是哪几组改动' })).closest('section') as HTMLElement
    const rows = within(groups).getAllByRole('listitem')
    expect(rows).toHaveLength(2)
    expect(within(groups).getByText('小禾的 AI（Claude）')).toBeInTheDocument()
    expect(within(groups).getByText('经 AI · 5 处')).toBeInTheDocument()
    expect(within(groups).getByText('1 处')).toBeInTheDocument()
    expect(within(groups).getAllByRole('button', { name: '恢复这一组改动' })).toHaveLength(2)
    // When each was made, and the AI's own note (openapi CompareChangeSet).
    expect(
      within(groups).getByRole('listitem', { name: /^小禾的 AI（Claude） \d+\/\d+ \d{2}:\d{2} 的改动$/ }),
    ).toBeInTheDocument()
    expect(within(groups).getByText('说明：给第 3 天写了每段怎么走')).toBeInTheDocument()
  })

  it('filters to what AI changed, keeping the full count in the summary', async () => {
    const { user } = renderApp(path)
    await screen.findByText('竹林步道')
    await user.click(screen.getByRole('switch', { name: '只看 AI 改的' }))
    await waitFor(() => expect(within(compareRegion()).queryByText('竹林步道')).not.toBeInTheDocument())
    expect(screen.getByText('一共 6 处，其中 5 处经 AI')).toBeInTheDocument()
    expect(screen.getByText('行程 新增 2 · 修改 3')).toBeInTheDocument()
    expect(within(compareRegion()).getByText('星原展望台看日落')).toBeInTheDocument()
  })

  it('opens the comparison from the banner, AI only', async () => {
    const { user, router } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '只看 AI 改的' }))
    await waitFor(() => expect(router.state.location.search).toContain('ai=1'))
    expect(screen.getByRole('switch', { name: '只看 AI 改的' })).toHaveAttribute('aria-checked', 'true')
  })

  it('shows the ledger and bookings, with each person’s balance effect, against an older version', async () => {
    const { user } = renderApp(path)
    await screen.findByText('一共 6 处，其中 5 处经 AI')
    await user.selectOptions(screen.getByLabelText('从这一版'), SAMPLE_HISTORY.snapshots.beforeHotel)

    expect(await screen.findByText('一共 9 处，其中 8 处经 AI')).toBeInTheDocument()
    expect(screen.getByText('行程 新增 2 · 修改 5 · 预订 1 处 · 账本 1 处')).toBeInTheDocument()
    const bookings = within(compareRegion()).getByRole('region', { name: '预订' })
    expect(within(bookings).getByText('状态：待订 → 已订')).toBeInTheDocument()
    const ledger = within(compareRegion()).getByRole('region', { name: '账本' })
    expect(within(ledger).getByText('河畔旅舍 2 晚')).toBeInTheDocument()
    expect(within(ledger).getByText('小禾应收多了 CN¥1,164.00')).toBeInTheDocument()
    expect(within(ledger).getByText('你应付多了 CN¥582.00')).toBeInTheDocument()
    expect(within(ledger).getByText('团团应付多了 CN¥582.00')).toBeInTheDocument()
  })

  it('compares two versions: no restore then', async () => {
    const { user } = renderApp(path)
    await screen.findByText('一共 6 处，其中 5 处经 AI')
    await user.selectOptions(screen.getByLabelText('从这一版'), SAMPLE_HISTORY.snapshots.hotelsBooked)
    await user.selectOptions(screen.getByLabelText('到'), SAMPLE_HISTORY.snapshots.final)
    expect(await screen.findByText('一共 2 处，其中 2 处经 AI')).toBeInTheDocument()
    expect(within(diffRow('雾川博物馆')).queryByRole('button', { name: '恢复' })).not.toBeInTheDocument()
    expect(screen.getByText('和"现在"比的时候，才能把差别恢复回去。')).toBeInTheDocument()
  })

  it('opens on one day from the itinerary link and can show all days', async () => {
    const { user } = renderApp(routes.compare(SAMPLE.bookId, { day: tripDay(1) }))
    expect(await screen.findByText(`只看 ${formatDayLabel(tripDay(1))}`)).toBeInTheDocument()
    await screen.findByText('竹林步道')
    expect(within(compareRegion()).queryByText('星原展望台看日落')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '看全部' }))
    expect(await within(compareRegion()).findByText('星原展望台看日落')).toBeInTheDocument()
  })

  it('lists every version, naming the automatic ones from their cause', async () => {
    renderApp(path)
    await screen.findByRole('heading', { name: '各版' })
    const final = version('出发前定稿')
    expect(within(final).getByText('定稿')).toBeInTheDocument()
    expect(within(final).getByText(/^小禾 · \d+\/\d+ \d\d:\d\d · 和现在差 6 处$/)).toBeInTheDocument()
    expect(within(final).queryByRole('button', { name: '设为定稿' })).not.toBeInTheDocument()

    const list = within(screen.getByRole('region', { name: '各版' }))
    const beforeAi = list.getAllByRole('listitem', { name: /^小禾的 AI 改动前 · \d+\/\d+ \d\d:\d\d$/ })
    expect(beforeAi).toHaveLength(2)
    expect(within(beforeAi[0] as HTMLElement).getByText('自动')).toBeInTheDocument()
    expect(within(version('第一版定稿')).getByText('以前的定稿')).toBeInTheDocument()
    expect(within(version('订完酒店')).queryByText('以前的定稿')).not.toBeInTheDocument()
    expect(within(version('订完酒店')).getByText(/^你 · .* · 和现在差 7 处$/)).toBeInTheDocument()
    expect(version(/^\d+\/\d+ 当天第一次改动前$/)).toBeInTheDocument()
    expect(within(version('订完酒店')).getByRole('button', { name: '设为定稿' })).toBeInTheDocument()
    expect(within(version('订完酒店')).getByRole('button', { name: '整版恢复' })).toBeInTheDocument()
  })

  it('marks a 定稿 in the pickers, since it keeps the name of the version it was set from', async () => {
    renderApp(path)
    const from = await screen.findByRole('combobox', { name: '从这一版' })
    expect(within(from).getByRole('option', { name: '出发前定稿（定稿）' })).toBeInTheDocument()
    expect(within(from).getByRole('option', { name: '订完酒店' })).toBeInTheDocument()
  })

  it('compares a version with now from the list', async () => {
    const { user } = renderApp(path)
    await screen.findByText('一共 6 处，其中 5 处经 AI')
    await user.click(within(version('订完酒店')).getByRole('button', { name: '和现在比' }))
    expect(await screen.findByText('一共 7 处，其中 6 处经 AI')).toBeInTheDocument()
    expect(screen.getByLabelText('从这一版')).toHaveDisplayValue('订完酒店')
  })

  it('asks for 100 versions a page and follows the cursor to the end', async () => {
    const seen: string[] = []
    server.use(
      http.get('*/api/v1/books/:bookId/snapshots', ({ request }) => {
        const q = new URL(request.url).searchParams
        seen.push(q.toString())
        const book = db.books[0]!
        const all = bookSnapshots(book.id).map((x) => viewSnapshot(x, book))
        return q.get('cursor')
          ? HttpResponse.json({ items: all.slice(2), next_cursor: null })
          : HttpResponse.json({ items: all.slice(0, 2), next_cursor: all[1]!.id })
      }),
    )
    renderApp(path)
    expect(await screen.findByRole('listitem', { name: '订完酒店' })).toBeInTheDocument()
    expect(seen).toEqual(['limit=100', `limit=100&cursor=${SAMPLE_HISTORY.snapshots.final}`])
  })

  it('works on a wide screen too', async () => {
    setViewport(1280)
    renderApp(path)
    expect(await screen.findByText('一共 6 处，其中 5 处经 AI')).toBeInTheDocument()
  })
})

describe('HistoryPage — states', () => {
  it('without versions: no 定稿, no comparison, one sentence', async () => {
    db.snapshots = []
    renderApp(path)
    expect(await screen.findByText('还没有定稿')).toBeInTheDocument()
    expect(screen.getByText('还没有存过版本。AI 每次动手之前会自动存一版，你也可以点"存一版"。')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: '对比' })).not.toBeInTheDocument()
  })

  it('uses the earliest version when there is no 定稿', async () => {
    for (const s of db.snapshots) s.is_current_final = false
    renderApp(path)
    expect(await screen.findByText('还没有定稿')).toBeInTheDocument()
    expect(await screen.findByText('一共 9 处，其中 8 处经 AI')).toBeInTheDocument()
    expect(screen.getByLabelText('从这一版')).toHaveDisplayValue(/^小禾的 AI 改动前/)
  })

  it('says when two versions do not differ', async () => {
    const { user } = renderApp(path)
    await screen.findByText('一共 6 处，其中 5 处经 AI')
    await user.selectOptions(screen.getByLabelText('从这一版'), SAMPLE_HISTORY.snapshots.final)
    await user.selectOptions(screen.getByLabelText('到'), SAMPLE_HISTORY.snapshots.final)
    expect(await screen.findByText('这两版一模一样，没有差别。')).toBeInTheDocument()
  })

  it('shows an error with retry when the versions do not load', async () => {
    server.use(http.get('*/api/v1/books/:bookId/snapshots', () => apiError('internal')))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    server.resetHandlers()
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { name: '各版' })).toBeInTheDocument()
  })

  it('shows an error inside the comparison when it cannot be computed', async () => {
    server.use(http.get('*/api/v1/books/:bookId/compare', () => apiError('internal')))
    renderApp(path)
    expect(
      await within(await screen.findByRole('region', { name: '对比' })).findByText('对比没能算出来。'),
    ).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '各版' })).toBeInTheDocument()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(path)
    await screen.findByText('竹林步道')
    expect(screen.queryByRole('button', { name: '存一版' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '恢复' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /恢复这一组/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '设为定稿' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '整版恢复' })).not.toBeInTheDocument()
  })
})
