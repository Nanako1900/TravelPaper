import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { lastBook, rememberLastBook } from '@/lib/lastBook'
import { renderApp } from '@/test/render'
import { resumeLastBook } from './launch'
import { routes } from './paths'

const GONE = '0195f000-0000-7000-8000-0000000fffff'

function setStandalone(on: boolean) {
  Object.defineProperty(window.navigator, 'standalone', { value: on, configurable: true })
}

afterEach(() => {
  delete (window.navigator as { standalone?: boolean }).standalone
  window.history.replaceState(null, '', '/')
})

describe('starting in the last book', () => {
  it('remembers the book that was opened', async () => {
    renderApp(routes.today(SAMPLE.bookId))
    await screen.findByRole('link', { name: '我的旅书' })
    expect(lastBook()).toBe(SAMPLE.bookId)
  })

  it('opens it on 今天 when launched from the home screen at /', () => {
    rememberLastBook(SAMPLE.bookId)
    setStandalone(true)
    window.history.replaceState(null, '', '/')
    resumeLastBook()
    expect(window.location.pathname).toBe(routes.today(SAMPLE.bookId))
  })

  it('stays on the list in a browser tab, on any other address, or with no book remembered', () => {
    rememberLastBook(SAMPLE.bookId)
    window.history.replaceState(null, '', '/')
    resumeLastBook()
    expect(window.location.pathname).toBe('/')

    setStandalone(true)
    window.history.replaceState(null, '', routes.connectAi())
    resumeLastBook()
    expect(window.location.pathname).toBe(routes.connectAi())

    window.localStorage.clear()
    window.history.replaceState(null, '', '/')
    resumeLastBook()
    expect(window.location.pathname).toBe('/')
  })

  it('goes back to the list, and forgets it, when that book is gone', async () => {
    rememberLastBook(GONE)
    const { router } = renderApp(routes.today(GONE))
    expect(await screen.findByRole('heading', { level: 1, name: '我的旅书' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
    expect(lastBook()).toBeNull()
  })

  it('has a way back to 我的旅书 on 今天', async () => {
    const { user, router } = renderApp(routes.today(SAMPLE.bookId))
    await user.click(await screen.findByRole('link', { name: '我的旅书' }))
    expect(await screen.findByRole('heading', { level: 1, name: '我的旅书' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })
})

describe('bottom navigation', () => {
  it('goes back to the top when the current tab is tapped again, without leaving the page', async () => {
    const scroll = vi.spyOn(window, 'scrollTo')
    const { user, router } = renderApp(routes.today(SAMPLE.bookId))
    const nav = await screen.findByRole('navigation', { name: '主导航' })
    await user.click(within(nav).getByRole('link', { name: '今天' }))
    expect(scroll).toHaveBeenCalledWith({ top: 0, behavior: 'smooth' })
    expect(router.state.location.key).toBe('default')
  })

  it('switches tab normally from a page under it', async () => {
    const { user, router } = renderApp(routes.activity(SAMPLE.bookId))
    const nav = await screen.findByRole('navigation', { name: '主导航' })
    await user.click(within(nav).getByRole('link', { name: '今天' }))
    await waitFor(() => expect(router.state.location.pathname).toBe(routes.today(SAMPLE.bookId)))
  })
})
