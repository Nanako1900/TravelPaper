import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'
import { routes } from './paths'

describe('routing', () => {
  it('shows the not-found page for an unknown book, with a way back to 我的旅书', async () => {
    const { user, router } = renderApp(routes.today('0195f000-0000-7000-8000-0000000fffff'))
    expect(await screen.findByRole('heading', { level: 1, name: '找不到这一页' })).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: '主导航' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('link', { name: '回到我的旅书' }))
    expect(await screen.findByRole('heading', { name: '我的旅书' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })

  it('shows the not-found page for an unknown address', async () => {
    renderApp('/nothing/here')
    expect(await screen.findByRole('heading', { level: 1, name: '找不到这一页' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '回到我的旅书' })).toHaveAttribute('href', '/')
    expect(screen.queryByText(/里程碑/)).not.toBeInTheDocument()
  })

  it('sends a logged-out visitor of a book back to the login entry', async () => {
    setScenario('logged-out')
    const { router } = renderApp(routes.today(SAMPLE.bookId))
    expect(await screen.findByRole('link', { name: '用 Nanako 登录' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })

  it.each([
    [routes.history(SAMPLE.bookId), '历史', 3],
    [routes.inbox(SAMPLE.bookId), '待整理', 4],
    [routes.book(SAMPLE.bookId), '旅书', 5],
    ['/me/ai', '连接 AI', 3],
  ])('%s renders a placeholder naming the page and milestone', async (path, title, milestone) => {
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: title })).toBeInTheDocument()
    expect(screen.getByText(`这一页在里程碑 ${milestone} 做。`)).toBeInTheDocument()
  })

  it('redirects /days to the first day before departure and lights 行程', async () => {
    const { router } = renderApp(routes.itinerary(SAMPLE.bookId))
    await screen.findByRole('heading', { level: 1, name: '行程' })
    expect(router.state.location.pathname).toMatch(/\/days\/\d{4}-\d{2}-\d{2}$/)
    expect(screen.getByRole('link', { name: /行程/ })).toHaveAttribute('aria-current', 'page')
  })
})

describe('RootLayout width', () => {
  const shell = () => document.querySelector('.max-w-content') as HTMLElement

  it('lets the itinerary ask for the wide column', async () => {
    renderApp(routes.itinerary(SAMPLE.bookId))
    await screen.findByRole('heading', { level: 1, name: '行程' })
    expect(shell()).toHaveClass('min-[1024px]:max-w-wide')
  })

  it('keeps every other page in the 480px column', async () => {
    renderApp(routes.bookings(SAMPLE.bookId))
    await screen.findByRole('heading', { level: 1, name: '预订清单' })
    expect(shell()).not.toHaveClass('min-[1024px]:max-w-wide')
  })
})
