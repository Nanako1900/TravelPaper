import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'
import { formatDayLabel } from '@/lib/time'
import { routes } from '@/app/paths'

const path = routes.join(SAMPLE.inviteToken)

/** Log in through the dev form as someone who is not in the 示例之旅 yet. */
async function devLoginAs(user: ReturnType<typeof renderApp>['user'], name: string) {
  await user.type(await screen.findByLabelText('名字'), name)
  await user.click(screen.getByRole('button', { name: '直接登录' }))
}

describe('JoinPage (/join/:token)', () => {
  it('shows a skeleton, then the cover: who invited, where, which days, who is in', async () => {
    db.loggedIn = false
    renderApp(path)
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')

    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
    expect(screen.getByText('小禾 邀请你一起去')).toBeInTheDocument()
    const book = db.books[0]
    if (!book) throw new Error('no book')
    expect(
      screen.getByText(`${formatDayLabel(book.start_date)} – ${formatDayLabel(book.end_date)} · 4 晚`),
    ).toBeInTheDocument()
    expect(screen.getByText('阿树、小禾已经在书里了')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: '小禾' })).toBeInTheDocument()
  })

  it('offers one button to log in that comes back to the claim step', async () => {
    db.loggedIn = false
    renderApp(path)
    const login = await screen.findByRole('link', { name: '用 Nanako 登录并加入' })
    expect(login).toHaveAttribute('href', '/auth/login?return_to=%2Fjoin%2Fsample-invite-token%2Fclaim')
    expect(screen.getByText('没有账号可以在登录页注册。旅书只读取你的名字和头像。')).toBeInTheDocument()
  })

  it('after dev login, the same invite offers 加入这本书', async () => {
    db.loggedIn = false
    const { user, router } = renderApp(path)
    await devLoginAs(user, '阿岚')
    const join = await screen.findByRole('link', { name: '加入这本书' })
    expect(join).toHaveAttribute('href', routes.claim(SAMPLE.inviteToken))
    expect(router.state.location.pathname).toBe(path)
  })

  it('tells a member they are already in, with a way into the book', async () => {
    renderApp(path)
    expect(await screen.findByText('你已经在这本书里了。')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '进入旅书' })).toHaveAttribute('href', `/b/${SAMPLE.bookId}`)
  })

  it('explains a closed invite', async () => {
    const invite = db.invite.get(SAMPLE.bookId)
    if (invite) invite.enabled = false
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '这个邀请链接用不了了' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '回到我的旅书' })).toHaveAttribute('href', '/')
  })

  it('explains an unknown invite the same way', async () => {
    renderApp(routes.join('no-such-token'))
    expect(await screen.findByRole('heading', { level: 1, name: '这个邀请链接用不了了' })).toBeInTheDocument()
  })

  it('shows an error with retry, and retry recovers', async () => {
    setScenario('error')
    const { user } = renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题')
    setScenario('default')
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
  })

  it('when signed in, has a way back to 我的旅书', async () => {
    renderApp(path)
    expect(await screen.findByRole('link', { name: '我的旅书' })).toHaveAttribute('href', '/')
  })

  it('shows no way back to a visitor who is not signed in', async () => {
    db.loggedIn = false
    renderApp(path)
    await screen.findByRole('link', { name: '用 Nanako 登录并加入' })
    expect(screen.queryByRole('link', { name: '我的旅书' })).not.toBeInTheDocument()
  })
})
