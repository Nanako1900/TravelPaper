import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'

describe('HomePage', () => {
  it('lists my books with dates, phase and members', async () => {
    renderApp('/')
    expect(await screen.findByRole('heading', { name: '我的旅书' })).toBeInTheDocument()
    const link = await screen.findByRole('link', { name: /示例之旅/ })
    expect(within(link).getByText('出发前')).toBeInTheDocument()
    expect(within(link).getByText(/5 天/)).toBeInTheDocument()
    expect(within(link).getByRole('img', { name: '团团（还没登录）' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '开一本' })).toHaveAttribute('href', '/new')
  })

  it('offers the way to connect an AI, with or without books', async () => {
    const { user } = renderApp('/')
    const entry = await screen.findByRole('link', { name: /连接 AI/ })
    expect(entry).toHaveAttribute('href', '/me/ai')
    await user.click(entry)
    expect(await screen.findByRole('heading', { name: '连接 AI' })).toBeInTheDocument()
  })

  it.each([
    ['server_error', 'Nanako 那边出了点问题，没能登录。过一会儿再试。'],
    ['temporarily_unavailable', '登录的人有点多，暂时没能登录。等一会儿再试。'],
    ['authorization_failed', '没能登录：Nanako 没有确认这次登录。再试一次。'],
    ['something_new', '没能登录，再试一次。'],
    ['toString', '没能登录，再试一次。'],
  ])('says in words why the login failed (%s), then takes the code out of the address', async (code, words) => {
    setScenario('logged-out')
    const { router } = renderApp(`/?login_error=${code}`)
    expect(await screen.findByRole('alert')).toHaveTextContent(words)
    expect(screen.getByRole('link', { name: '用 Nanako 登录' })).toBeInTheDocument()
    await waitFor(() => expect(router.state.location.search).toBe(''))
    expect(screen.getByRole('alert')).toHaveTextContent(words)
    expect(screen.queryByText(code)).not.toBeInTheDocument()
  })

  it('says nothing about a login that was not asked about', async () => {
    setScenario('logged-out')
    renderApp('/')
    await screen.findByRole('link', { name: '用 Nanako 登录' })
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('shows the login entry when logged out, and dev login signs in', async () => {
    setScenario('logged-out')
    const { user } = renderApp('/')
    const login = await screen.findByRole('link', { name: '用 Nanako 登录' })
    expect(login).toHaveAttribute('href', '/auth/login?return_to=%2F')

    await user.click(screen.getByRole('button', { name: '直接登录' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('写一个名字')
    expect(screen.getByLabelText('名字')).toHaveAttribute('aria-invalid', 'true')

    setScenario('default')
    await user.type(screen.getByLabelText('名字'), '阿树')
    await user.click(screen.getByRole('button', { name: '直接登录' }))
    expect(await screen.findByRole('heading', { name: '我的旅书' })).toBeInTheDocument()
  })

  it('goes straight back to the login entry after logging out', async () => {
    const { user } = renderApp('/')
    await screen.findByRole('link', { name: /示例之旅/ })
    await user.click(screen.getByRole('button', { name: '退出登录' }))
    expect(await screen.findByRole('link', { name: '用 Nanako 登录' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: '我的旅书' })).not.toBeInTheDocument()
    expect(screen.queryByText('登录已过期，请重新登录。')).not.toBeInTheDocument()
  })

  it('shows the empty state when there are no books', async () => {
    setScenario('empty')
    renderApp('/')
    expect(await screen.findByText(/还没有旅书/)).toBeInTheDocument()
  })

  it('shows an error with retry', async () => {
    setScenario('error')
    renderApp('/')
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题')
    expect(within(alert).getByRole('button', { name: '重试' })).toBeInTheDocument()
  })
})
