import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Item } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_CHANGES } from '@/mocks/fixtures/sampleChanges'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { uuid } from '@/mocks/ids'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'
import { entry } from './testUtils'

const path = routes.activity(SAMPLE.bookId)
const DAY_THREE = '给第 3 天写了每段怎么走'
const MORNING = '把雾川一日的博物馆挪到上午，竹林步道改到下午三点'

const item = (n: number): Item | undefined => db.items.find((i) => i.id === uuid(0x200 + n))

describe('ActivityPage list', () => {
  it('shows a skeleton, then manual saves as one line and AI groups labelled in text', async () => {
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(await screen.findByRole('heading', { level: 1, name: '动态' })).toBeInTheDocument()
    await waitForPage()

    expect(await screen.findByText(/^你 · \d+\/\d+ \d\d:\d\d · 改了日程「竹林步道」的时间$/)).toBeInTheDocument()
    const ai = within(entry(DAY_THREE))
    expect(ai.getByText(/^小禾的 AI（Claude） · \d+\/\d+ \d\d:\d\d$/)).toBeInTheDocument()
    expect(ai.getByText('经 AI · 5 处')).toBeInTheDocument()
    expect(within(entry(MORNING)).getByText(/^你的 AI（Claude） · /)).toBeInTheDocument()
  })

  it('phrases and expands from the ops the list carries, without loading each set', async () => {
    const details: string[] = []
    server.use(
      http.get('*/api/v1/books/:bookId/changes/:csId', ({ params }) => {
        details.push(String(params.csId))
        return undefined
      }),
    )
    const { user } = renderApp(path)
    expect(await screen.findByText(/改了日程「竹林步道」的时间$/)).toBeInTheDocument()
    await user.click(within(entry(DAY_THREE)).getByRole('button', { name: '展开每一处' }))
    expect(await within(entry(DAY_THREE)).findByText('时间：10:30 → 10:00')).toBeInTheDocument()
    expect(details).toEqual([])
  })

  it('loads the rest of a set only when the list cut its ops short', async () => {
    const cs = db.changeSets.find((c) => c.id === SAMPLE_CHANGES.dayThreeAi)
    const retime = db.ops.get(SAMPLE_CHANGES.dayThreeAi)?.[2]
    if (!retime) throw new Error('fixture')
    const many = Array.from({ length: 25 }, () => retime)
    db.ops.set(SAMPLE_CHANGES.dayThreeAi, many)
    if (cs) cs.op_count = many.length
    const details: string[] = []
    server.use(
      http.get('*/api/v1/books/:bookId/changes/:csId', ({ params }) => {
        details.push(String(params.csId))
        return undefined
      }),
    )
    const { user } = renderApp(path)
    await screen.findByText(DAY_THREE)
    expect(details).toEqual([])
    await user.click(within(entry(DAY_THREE)).getByRole('button', { name: '展开每一处' }))
    await waitFor(() => expect(within(entry(DAY_THREE)).getAllByText('~ 修改')).toHaveLength(25))
    expect(details).toEqual([SAMPLE_CHANGES.dayThreeAi])
  })

  it('lists newest first', async () => {
    renderApp(path)
    await screen.findByText(DAY_THREE)
    await screen.findByText(/改了日程「竹林步道」的时间$/)
    const feed = screen.getByRole('region', { name: '动态' })
    const order = within(feed)
      .getAllByRole('listitem')
      .map((li) => li.textContent ?? '')
    expect(order[0]).toContain('改了日程「竹林步道」的时间')
    expect(order[1]).toContain(DAY_THREE)
    expect(order[2]).toContain(MORNING)
  })

  it('expands an AI group to show each operation with symbol and word', async () => {
    const { user } = renderApp(path)
    await screen.findByText(DAY_THREE)
    const group = entry(DAY_THREE)
    const toggle = within(group).getByRole('button', { name: '展开每一处' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await user.click(toggle)

    expect(await within(group).findByText('时间：10:30 → 10:00')).toBeInTheDocument()
    expect(within(group).getAllByText('+ 新增')).toHaveLength(2)
    expect(within(group).getAllByText('~ 修改')).toHaveLength(3)
    expect(within(group).getByText('退房，寄存行李')).toBeInTheDocument()
    expect(within(group).getAllByText('一条路段')).toHaveLength(2)
    expect(within(group).getByRole('button', { name: '收起' })).toHaveAttribute('aria-expanded', 'true')
  })

  it('loads older change sets page by page', async () => {
    for (let n = 1; n <= 20; n += 1) {
      db.changeSets.push({
        id: uuid(0x5100 + n),
        book_id: SAMPLE.bookId,
        created_at: new Date(Date.now() - (5000 + n) * 60_000).toISOString(),
        actor: { member_id: SAMPLE.members.he, via: 'mcp', ai_connection_id: uuid(0x701), client_name: 'Claude' },
        summary: `示例改动 ${n}`,
        status: 'applied',
        op_count: 1,
        pre_snapshot_id: null,
      })
    }
    const { user } = renderApp(path)
    expect(await screen.findByText(/示例改动 15$/)).toBeInTheDocument()
    expect(screen.queryByText(/示例改动 16$/)).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '再看更早的' }))
    expect(await screen.findByText(/示例改动 20$/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '再看更早的' })).not.toBeInTheDocument()
    expect(screen.getByText('没有更早的了。')).toBeInTheDocument()
  })

  it('shows the empty state for a book with no changes yet', async () => {
    db.changeSets = []
    renderApp(path)
    expect(await screen.findByText(/这本书还没有改动/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '让 AI 填' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '加一项' })).not.toBeInTheDocument()
    expect(await screen.findByText('回收站是空的。')).toBeInTheDocument()
  })

  it('shows a Chinese error with 重试 and recovers', async () => {
    server.use(
      http.get('*/api/v1/books/:bookId/changes', ({ request }) =>
        new URL(request.url).searchParams.get('status') ? undefined : apiError('internal'),
      ),
    )
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    server.resetHandlers()
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByText(DAY_THREE)).toBeInTheDocument()
  })

  it('hides undo, confirm and restore in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(path)
    await screen.findByText(DAY_THREE)
    expect(screen.queryByRole('button', { name: /撤回/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '生效' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^恢复/ })).not.toBeInTheDocument()
  })
})

describe('ActivityPage held groups', () => {
  it('puts held groups on top; only the AI owner sees 生效 and 丢弃', async () => {
    renderApp(path)
    const held = (await screen.findByRole('heading', { name: '等确认' })).closest('section') as HTMLElement
    const mine = within(held).getByText('最后一天的早市改到 9 点，删了买点心那条').closest('li') as HTMLElement
    const his = within(held).getByText('给看星星那条加了一句备注').closest('li') as HTMLElement

    expect(within(mine).getByRole('button', { name: '生效' })).toBeInTheDocument()
    expect(within(mine).getByRole('button', { name: '丢弃' })).toBeInTheDocument()
    expect(within(his).queryByRole('button', { name: '生效' })).not.toBeInTheDocument()
    expect(within(his).queryByRole('button', { name: '丢弃' })).not.toBeInTheDocument()
    expect(within(his).getByText('等小禾本人确认')).toBeInTheDocument()
    expect(within(his).getAllByText('等确认').length).toBeGreaterThan(0)
  })

  it('confirms my held group: it takes effect and moves into the list', async () => {
    const { user } = renderApp(path)
    const summary = '最后一天的早市改到 9 点，删了买点心那条'
    await screen.findByText(summary)
    await user.click(within(entry(summary)).getByRole('button', { name: '生效' }))

    expect(await screen.findByText('已生效')).toBeInTheDocument()
    await waitFor(() => expect(item(17)?.time).toEqual({ kind: 'exact', start: '09:00' }))
    expect(item(19)).toBeUndefined()
    const feed = screen.getByRole('region', { name: '动态' })
    expect(await within(feed).findByText(summary)).toBeInTheDocument()
    expect(db.changeSets.find((c) => c.id === SAMPLE_CHANGES.heldMine)?.status).toBe('applied')
  })

  it('discards my held group', async () => {
    const { user } = renderApp(path)
    const summary = '最后一天的早市改到 9 点，删了买点心那条'
    await screen.findByText(summary)
    await user.click(within(entry(summary)).getByRole('button', { name: '丢弃' }))

    expect((await screen.findAllByText('已丢弃')).length).toBeGreaterThan(0)
    const feed = screen.getByRole('region', { name: '动态' })
    const row = (await within(feed).findByText(summary)).closest('li') as HTMLElement
    expect(within(row).getByText('已丢弃')).toBeInTheDocument()
    expect(item(19)).toBeDefined()
  })
})
