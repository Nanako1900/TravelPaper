import { screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'

const path = routes.settings(SAMPLE.bookId)
const book = () => {
  const b = db.books[0]
  if (!b) throw new Error('fixture')
  return b
}
const region = (name: string) => screen.getByRole('region', { name })

describe('这本书 — name, archive, states', () => {
  it('is reached from 今天', async () => {
    const { user, router } = renderApp(routes.today(SAMPLE.bookId))
    await user.click(await screen.findByRole('link', { name: '这本书的设置' }))
    expect(await screen.findByRole('heading', { level: 1, name: '这本书' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(path)
  })

  it('renames the book with If-Match, then undoes it', async () => {
    const seen: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'PATCH') seen.push(request.headers.get('If-Match'))
    })
    const { user } = renderApp(path)
    const input = await screen.findByRole('textbox', { name: '书名' })
    await user.clear(input)
    await user.type(input, '雾川星原五日')
    await user.click(screen.getByRole('button', { name: '保存书名' }))
    expect(await screen.findByText('已改书名')).toBeInTheDocument()
    expect(book().title).toBe('雾川星原五日')
    expect(seen).toEqual(['"3"'])

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(book().title).toBe('示例之旅'))
    server.events.removeAllListeners()
  })

  it('shows the other version when someone renamed it first, and can keep mine', async () => {
    const { user } = renderApp(path)
    const input = await screen.findByRole('textbox', { name: '书名' })
    Object.assign(book(), { title: '小禾起的名字', version: 4, updated_by_member_id: SAMPLE.members.he })
    await user.clear(input)
    await user.type(input, '我的名字')
    await user.click(screen.getByRole('button', { name: '保存书名' }))
    const alert = await within(region('书名')).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('现在是「小禾起的名字」')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(book().title).toBe('我的名字'))
  })

  it('archives and unarchives; archived, only 取消归档 is left', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '归档这本书' }))
    expect(await screen.findByRole('note')).toHaveTextContent('这本书已归档')
    expect(book().archived).toBe(true)
    expect(screen.getByRole('textbox', { name: '书名' })).toBeDisabled()
    expect(screen.queryByRole('button', { name: '删除这本书' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^改「/ })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '取消归档' }))
    await waitFor(() => expect(book().archived).toBe(false))
  })

  it('shows a Chinese error with 重试', async () => {
    server.use(http.get(api('/books/:bookId'), () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('textbox', { name: '书名' })).toBeInTheDocument()
  })
})

describe('这本书 — invite link', () => {
  it('turns the link off and on, and swaps it for a new one', async () => {
    const { user } = renderApp(path)
    const invite = await screen.findByRole('region', { name: '邀请链接' })
    const url = (await within(invite).findByRole('textbox', { name: '邀请链接' })) as HTMLInputElement
    const old = url.value
    expect(old).toContain(`/join/${SAMPLE.inviteToken}`)

    await user.click(within(invite).getByRole('button', { name: '换一个新链接' }))
    expect(await screen.findByText('已换成新链接')).toBeInTheDocument()
    await waitFor(() =>
      expect((within(invite).getByRole('textbox', { name: '邀请链接' }) as HTMLInputElement).value).not.toBe(old),
    )

    await user.click(within(invite).getByRole('switch', { name: '邀请链接' }))
    expect(await screen.findByText('邀请链接已关闭')).toBeInTheDocument()
    await waitFor(() => expect(within(invite).queryByRole('textbox')).not.toBeInTheDocument())
    expect(db.invite.get(SAMPLE.bookId)?.enabled).toBe(false)

    await user.click(within(invite).getByRole('switch', { name: '邀请链接' }))
    expect(await within(invite).findByRole('textbox', { name: '邀请链接' })).toBeInTheDocument()
  })
})

describe('这本书 — delete with a second yes', () => {
  it('asks for a second person, and the request can be cancelled', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '删除这本书' }))
    const sheet = await screen.findByRole('dialog', { name: '删除《示例之旅》？' })
    await user.click(within(sheet).getByRole('button', { name: '发起删除' }))
    expect(await screen.findByText('你发起了删除，等另一位同行人同意。')).toBeInTheDocument()
    expect(book().pending_deletion?.requested_by_member_id).toBe(SAMPLE.members.me)
    expect(screen.queryByRole('button', { name: '同意删除' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤销删除' }))
    expect(await screen.findByText('已撤销删除')).toBeInTheDocument()
    expect(book().pending_deletion).toBeNull()
  })

  it("approves someone else's request; the book can be restored from 我的旅书 within 7 days", async () => {
    book().pending_deletion = { requested_by_member_id: SAMPLE.members.he, requested_at: new Date().toISOString() }
    const { user, router } = renderApp(path)
    expect(await screen.findByText('小禾想删除这本书')).toBeInTheDocument()
    // Only the person who asked can take it back.
    expect(screen.queryByRole('button', { name: '撤销删除' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '同意删除' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(book().deleted_at).toBeTruthy()

    const deleted = await screen.findByRole('region', { name: '最近删除' })
    expect(within(deleted).getByText(/前可以恢复$/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /示例之旅/ })).not.toBeInTheDocument()
    await user.click(within(deleted).getByRole('button', { name: '恢复《示例之旅》' }))
    expect(await screen.findByRole('link', { name: /示例之旅/ })).toBeInTheDocument()
    expect(book().deleted_at).toBeNull()
  })

  it('takes effect at once when nobody else is logged in', async () => {
    const he = db.members.find((m) => m.id === SAMPLE.members.he)
    if (he) he.claimed = false
    const { user, router } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '删除这本书' }))
    const sheet = await screen.findByRole('dialog', { name: '删除《示例之旅》？' })
    expect(sheet).toHaveTextContent('删除马上生效')
    await user.click(within(sheet).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(await screen.findByText('这本书已删除，7 天内可以恢复')).toBeInTheDocument()
  })

  it('shows the not-found page for a deleted book', async () => {
    book().deleted_at = new Date().toISOString()
    renderApp(routes.today(SAMPLE.bookId))
    expect(await screen.findByRole('heading', { level: 1, name: '找不到这一页' })).toBeInTheDocument()
  })
})
