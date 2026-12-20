import { screen, waitFor } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { routes } from '@/app/paths'

const token = SAMPLE.inviteToken
const claimPath = routes.claim(token)
const bookPath = `/b/${SAMPLE.bookId}`

/** A logged-in account that is not in the 示例之旅 yet. */
function asStranger(name = '阿岚') {
  db.user = { ...db.user, display_name: name }
}

function member(name: string) {
  return db.members.find((m) => m.book_id === SAMPLE.bookId && m.name === name)
}

describe('ClaimPage (/join/:token/claim)', () => {
  it('runs the whole join: logged out → login → claim a name → the book', async () => {
    db.loggedIn = false
    const { user, router } = renderApp(routes.join(token))

    await user.type(await screen.findByLabelText('名字'), '阿岚')
    await user.click(screen.getByRole('button', { name: '直接登录' }))
    await user.click(await screen.findByRole('link', { name: '加入这本书' }))

    expect(await screen.findByRole('heading', { level: 1, name: '你是哪一位？' })).toBeInTheDocument()
    expect(screen.getByText('已登录：阿岚')).toBeInTheDocument()
    expect(screen.getByText('点一个选项继续。')).toBeInTheDocument()
    const enter = screen.getByRole('button', { name: '以 阿岚 的身份进入' })
    expect(enter).toBeDisabled()

    await user.click(screen.getByRole('radio', { name: /团团/ }))
    expect(screen.getByText(/认领后，书里的“团团”就是你/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '我是团团，进入旅书' }))

    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
    expect(member('团团')).toMatchObject({ claimed: true, version: 2 })
    expect(db.members.filter((m) => m.book_id === SAMPLE.bookId)).toHaveLength(3)
  })

  it('sends the chosen member id, without If-Match', async () => {
    asStranger()
    const tuan = member('团团')
    let sent: { ifMatch: string | null; body: unknown } | null = null
    server.use(
      http.post(api('/invites/:token/accept'), async ({ request }) => {
        sent = { ifMatch: request.headers.get('If-Match'), body: await request.clone().json() }
      }),
    )
    const { user, router } = renderApp(claimPath)
    await user.click(await screen.findByRole('radio', { name: /团团/ }))
    await user.click(screen.getByRole('button', { name: '我是团团，进入旅书' }))
    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
    expect(sent).toEqual({ ifMatch: null, body: { member_id: tuan?.id } })
  })

  it('joins under the account name when none of the names is mine', async () => {
    asStranger()
    const { user, router } = renderApp(claimPath)
    await user.click(await screen.findByRole('radio', { name: /都不是，用“阿岚”加入/ }))
    expect(screen.getByText('会把“阿岚”加进同行人，其他名字继续等人认领。')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '以 阿岚 的身份进入' }))

    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
    expect(member('阿岚')).toMatchObject({ claimed: true })
    expect(member('团团')).toMatchObject({ claimed: false })
  })

  it('skips the question when there is nothing to claim', async () => {
    const tuan = member('团团')
    if (tuan) tuan.claimed = true
    asStranger()
    const { router } = renderApp(claimPath)
    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
    expect(screen.queryByRole('heading', { name: '你是哪一位？' })).not.toBeInTheDocument()
    expect(member('阿岚')).toMatchObject({ claimed: true })
  })

  it('shows an error with retry when joining fails, and retry joins', async () => {
    const tuan = member('团团')
    if (tuan) tuan.claimed = true
    asStranger()
    let fail = true
    server.use(http.post(api('/invites/:token/accept'), () => (fail ? apiError('internal') : undefined)))
    const { user, router } = renderApp(claimPath)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('没能加入。')
    expect(alert).toHaveTextContent('服务器出了点问题')
    fail = false
    await user.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
  })

  it('goes straight to the book when the visitor is already a member', async () => {
    const { router } = renderApp(claimPath)
    await waitFor(() => expect(router.state.location.pathname).toBe(bookPath))
    expect(db.members.filter((m) => m.book_id === SAMPLE.bookId)).toHaveLength(3)
  })

  it('sends a logged-out visitor back to the cover', async () => {
    db.loggedIn = false
    const { router } = renderApp(claimPath)
    expect(await screen.findByRole('link', { name: '用 Nanako 登录并加入' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe(routes.join(token))
  })

  it('when someone else takes the name first, says so and keeps the choice open', async () => {
    asStranger()
    const { user } = renderApp(claimPath)
    await user.click(await screen.findByRole('radio', { name: /团团/ }))
    const tuan = member('团团')
    if (tuan) Object.assign(tuan, { claimed: true, version: 2 }) // 团团 logs in on another phone
    await user.click(screen.getByRole('button', { name: '我是团团，进入旅书' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('这个名字刚被别人认领了，换一个吧。')
    await waitFor(() => expect(screen.queryByRole('radio', { name: /团团/ })).not.toBeInTheDocument())
    expect(screen.getByRole('radio', { name: /都不是/ })).not.toBeChecked()
    expect(screen.getByRole('heading', { name: '你是哪一位？' })).toBeInTheDocument()
    expect(member('阿岚')).toBeUndefined()
  })

  it('explains a closed invite', async () => {
    asStranger()
    const invite = db.invite.get(SAMPLE.bookId)
    if (invite) invite.enabled = false
    renderApp(claimPath)
    expect(await screen.findByRole('heading', { level: 1, name: '这个邀请链接用不了了' })).toBeInTheDocument()
  })

  it('has a way back to the invite, for the home-screen app with no back button', async () => {
    asStranger()
    renderApp(claimPath)
    await screen.findByRole('heading', { level: 1, name: '你是哪一位？' })
    expect(screen.getByRole('link', { name: '返回' })).toHaveAttribute('href', routes.join(token))
  })
})
