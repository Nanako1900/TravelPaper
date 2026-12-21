import { screen, waitFor, within } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import type { CompletenessIssue } from '@/api/completeness'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { db, dayKey } from '@/mocks/db'
import { SAMPLE_CANDIDATES as C } from '@/mocks/fixtures/sampleCandidates'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { gapLines } from './gapLines'

const B = SAMPLE.bookId

describe('这一天还缺什么', () => {
  it('stays one folded line, and opens into gaps that lead to where they are filled', async () => {
    const { user, router } = renderApp(routes.day(B, tripDay(3)))
    const region = await screen.findByRole('region', { name: '这一天还缺的内容' })
    const toggle = within(region).getByRole('button', { name: /这一天还缺 \d+ 处/ })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(within(region).queryByRole('list')).not.toBeInTheDocument()

    await user.click(toggle)
    expect(within(region).getByRole('link', { name: '连接 AI' })).toHaveAttribute('href', routes.connectAi())
    expect(within(region).getByText(/这些通常可以交给你的 AI 去补/)).toBeInTheDocument()
    const stay = within(region).getByRole('link', { name: /「最后一晚住哪」还没定/ })
    expect(
      within(region).getByRole('link', { name: '「最后一晚住哪」的备选「继续住星原山庄」没有图片' }),
    ).toBeInTheDocument()
    expect(within(region).getByRole('link', { name: '「湖边骑车」到「荞麦面午饭」之间还没写怎么走' })).toHaveAttribute(
      'href',
      routes.route(B, tripDay(3)),
    )
    await user.click(stay)
    await waitFor(() => expect(router.state.location.pathname).toBe(routes.item(B, tripDay(3), C.stayItem)))
  })

  it('opens the day’s editor for a missing city', async () => {
    const meta = db.dayMeta.get(dayKey(B, tripDay(3)))
    if (meta) meta.city = null
    const { user } = renderApp(routes.day(B, tripDay(3)))
    await user.click(await screen.findByRole('button', { name: /这一天还缺/ }))
    await user.click(screen.getByRole('button', { name: '这一天还没写城市' }))
    expect(await screen.findByRole('dialog', { name: '改这一天' })).toBeInTheDocument()
  })

  it('shows nothing when the day is complete, and nothing in an archived book', async () => {
    let asked = 0
    server.use(
      http.get(api('/books/:bookId/completeness'), ({ request }) => {
        asked++
        const date = new URL(request.url).searchParams.get('date') ?? ''
        return HttpResponse.json({ issue_count: 0, days: [{ date, issues: [] }] })
      }),
    )
    const { unmount } = renderApp(routes.day(B, tripDay(0)))
    await screen.findByRole('button', { name: /老街散步/ })
    await waitFor(() => expect(asked).toBeGreaterThan(0))
    expect(screen.queryByRole('region', { name: '这一天还缺的内容' })).not.toBeInTheDocument()
    unmount()
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(routes.day(B, tripDay(3)))
    await screen.findByRole('button', { name: /湖边骑车/ })
    expect(screen.queryByRole('region', { name: '这一天还缺的内容' })).not.toBeInTheDocument()
  })
})

describe('gapLines', () => {
  const item = (id: string, title: string) => ({ id, title }) as Item
  const items = [item('a', '早市'), item('b', '退房')]

  it('words every code and leads each to its place, with a plain line for codes it does not know', () => {
    const issues = [
      { code: 'missing_day_photo' },
      { code: 'missing_address', item_id: 'a' },
      { code: 'missing_leg', from_item_id: null, to_item_id: 'a' },
      { code: 'time_order_conflict', previous_item_id: 'a', item_id: 'b' },
      { code: 'something_new', item_id: 'b' },
    ] as CompletenessIssue[]
    const lines = gapLines('bk', '2027-01-03', issues, items)
    expect(lines.map((l) => l.text)).toEqual([
      '这一天还没有配图',
      '「早市」缺地址',
      '住处到「早市」之间还没写怎么走',
      '「早市」和「退房」的时间先后对不上',
      '还有一处要补，打开看看',
    ])
    expect(lines.map((l) => l.target)).toEqual([
      { kind: 'dayPhoto' },
      { kind: 'link', to: routes.item('bk', '2027-01-03', 'a') },
      { kind: 'link', to: routes.route('bk', '2027-01-03') },
      { kind: 'link', to: routes.item('bk', '2027-01-03', 'b') },
      { kind: 'link', to: routes.item('bk', '2027-01-03', 'b') },
    ])
  })
})
