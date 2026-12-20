import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_HISTORY } from '@/mocks/fixtures/sampleHistory'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'

const path = routes.connectAi()
const mine = () => db.aiConnections.find((c) => c.id === SAMPLE_HISTORY.connections.mine)

function card(client: string): HTMLElement {
  const el = screen.getByRole('heading', { level: 3, name: client }).closest('li')
  if (!el) throw new Error(`no card for ${client}`)
  return el
}

describe('ConnectAiPage', () => {
  it('shows a skeleton, then my connections: client, books, access, hold switch', async () => {
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(await screen.findByRole('heading', { level: 1, name: '连接 AI' })).toBeInTheDocument()

    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    const claude = within(card('Claude'))
    expect(claude.getByText('可以改')).toBeInTheDocument()
    expect(claude.getByText(/^连接于 \d+\/\d+ \d\d:\d\d · 上次用 \d+\/\d+ \d\d:\d\d$/)).toBeInTheDocument()
    expect(await claude.findByText('能碰：示例之旅')).toBeInTheDocument()
    expect(claude.getByText('能替你开新书')).toBeInTheDocument()
    expect(claude.getByRole('switch', { name: '改动先等我确认' })).toHaveAttribute('aria-checked', 'false')

    const reader = within(card('灯塔笔记'))
    expect(reader.getByText('只读')).toBeInTheDocument()
    expect(reader.getByText(/还没用过$/)).toBeInTheDocument()
    expect(reader.getByText('还没选书，它什么都碰不到')).toBeInTheDocument()
    expect(reader.getByRole('switch', { name: '改动先等我确认' })).toBeDisabled()

    // With connections, the three steps read "再连一个".
    expect(screen.getByRole('heading', { name: '再连一个' })).toBeInTheDocument()
    expect(screen.getByText(`${window.location.origin}/mcp`)).toBeInTheDocument()
  })

  it('copies the MCP address', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '复制地址' }))
    expect(await screen.findByRole('button', { name: '已复制' })).toBeInTheDocument()
    expect(await navigator.clipboard.readText()).toBe(`${window.location.origin}/mcp`)
  })

  it('makes connecting the next step when there is no connection yet', async () => {
    db.aiConnections = []
    renderApp(path)
    expect(await screen.findByText('还没有连接 AI。照下面三步做，连好之后会出现在这里。')).toBeInTheDocument()
    const steps = screen.getByRole('heading', { name: '三步连上' }).closest('section') as HTMLElement
    expect(within(steps).getByRole('heading', { name: /复制 MCP 地址/ })).toBeInTheDocument()
    expect(within(steps).getByRole('heading', { name: /加到你的 AI 客户端里/ })).toBeInTheDocument()
    expect(within(steps).getByRole('heading', { name: /登录，选范围/ })).toBeInTheDocument()
    expect(within(steps).getByText(/Nanako 的登录和授权页/)).toBeInTheDocument()
  })

  it('shows an error with retry', async () => {
    server.use(http.get('*/api/v1/me/ai-connections', () => apiError('internal')))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    server.resetHandlers()
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { level: 3, name: 'Claude' })).toBeInTheDocument()
  })

  it('says to log in again when the session is gone', async () => {
    setScenario('logged-out')
    renderApp(path)
    expect(await screen.findByText('登录已过期，请重新登录。')).toBeInTheDocument()
  })

  it('turns "改动先等我确认" on, then undoes it from the toast', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    await user.click(within(card('Claude')).getByRole('switch', { name: '改动先等我确认' }))

    expect(await screen.findByText('已打开：改动先等你确认')).toBeInTheDocument()
    await waitFor(() =>
      expect(within(card('Claude')).getByRole('switch', { name: '改动先等我确认' })).toHaveAttribute(
        'aria-checked',
        'true',
      ),
    )
    expect(mine()?.hold_changes).toBe(true)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('已改回去')).toBeInTheDocument()
    await waitFor(() => expect(mine()?.hold_changes).toBe(false))
  })

  it('changes which books it reaches and whether it may write', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 3, name: '灯塔笔记' })
    await user.click(within(card('灯塔笔记')).getByRole('button', { name: '改范围' }))

    const sheet = await screen.findByRole('dialog', { name: '灯塔笔记 能碰什么' })
    await user.click(await within(sheet).findByRole('checkbox', { name: '示例之旅' }))
    await user.click(within(sheet).getByRole('radio', { name: '可以改' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByText('范围已保存')).toBeInTheDocument()
    expect(await within(card('灯塔笔记')).findByText('能碰：示例之旅')).toBeInTheDocument()
    const reader = db.aiConnections.find((c) => c.id === SAMPLE_HISTORY.connections.myReader)
    expect(reader).toMatchObject({ book_ids: [SAMPLE.bookId], access: 'write', version: 2 })
  })

  it('never saves read-only together with opening new books', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    await user.click(within(card('Claude')).getByRole('button', { name: '改范围' }))

    const sheet = await screen.findByRole('dialog', { name: 'Claude 能碰什么' })
    expect(within(sheet).getByRole('checkbox', { name: '能替我开新书' })).toBeChecked()
    await user.click(within(sheet).getByRole('radio', { name: '只读' }))
    expect(within(sheet).getByRole('checkbox', { name: '能替我开新书' })).not.toBeChecked()
    expect(within(sheet).getByRole('checkbox', { name: '能替我开新书' })).toBeDisabled()
    expect(within(sheet).getByText('开新书要先选"可以改"。')).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    expect(await screen.findByText('范围已保存')).toBeInTheDocument()
    expect(mine()).toMatchObject({ access: 'read', can_create_books: false })
  })

  it('the mock refuses read-only that may still open books, like the server (400 can_create_books)', async () => {
    const { request } = await import('@/api/client')
    const conn = mine()
    if (!conn) throw new Error('fixture')
    await expect(
      request(`/me/ai-connections/${conn.id}`, { method: 'PATCH', ifMatch: conn.version, body: { access: 'read' } }),
    ).rejects.toMatchObject({ code: 'invalid_request', details: { fields: ['can_create_books'] } })
    expect(mine()).toMatchObject({ access: 'write', can_create_books: true })
  })

  it('reads every page of connections', async () => {
    const seen: string[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.url.includes('/me/ai-connections')) seen.push(new URL(request.url).search)
    })
    db.aiConnections = Array.from({ length: 101 }, (_, i) => ({
      ...(mine() as NonNullable<ReturnType<typeof mine>>),
      id: `0195f000-0000-7000-8000-${String(i).padStart(12, '0')}`,
      client_name: `客户端 ${i}`,
      created_at: new Date(Date.UTC(2026, 0, 1, 0, i)).toISOString(),
    }))
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 3, name: '客户端 0' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 3, name: '客户端 100' })).toBeInTheDocument()
    expect(seen).toHaveLength(2)
    expect(seen[0]).toContain('limit=100')
    server.events.removeAllListeners()
  })

  it('shows a version conflict and lets me keep mine', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    const conn = mine()
    if (!conn) throw new Error('fixture')
    // Changed in another tab meanwhile (read-only never opens books: openapi AIConnection 0.7.0).
    Object.assign(conn, { access: 'read', can_create_books: false, version: conn.version + 1 })

    await user.click(within(card('Claude')).getByRole('switch', { name: '改动先等我确认' }))
    const alert = await within(card('Claude')).findByRole('alert')
    expect(alert).toHaveTextContent('有人刚改过这条')
    expect(alert).toHaveTextContent('只读 · 能碰：示例之旅')

    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(mine()?.hold_changes).toBe(true))
    await waitFor(() => expect(within(card('Claude')).queryByRole('alert')).not.toBeInTheDocument())
  })

  it('disconnects only after confirming, immediately', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 3, name: 'Claude' })
    await user.click(within(card('Claude')).getByRole('button', { name: '断开' }))

    const sheet = await screen.findByRole('dialog', { name: '断开 Claude？' })
    expect(within(sheet).getByText(/马上就不能读写你的旅书了/)).toBeInTheDocument()
    await user.click(within(sheet).getByRole('button', { name: '先不断开' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(mine()).toBeDefined()

    await user.click(within(card('Claude')).getByRole('button', { name: '断开' }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '断开' }))
    expect(await screen.findByText('已断开 Claude')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('heading', { level: 3, name: 'Claude' })).not.toBeInTheDocument())
    expect(mine()).toBeUndefined()
  })
})
