import { act, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'

/** Requests for the list of books, the data behind 我的旅书. */
function countBookLists(): () => number {
  let n = 0
  server.events.on('request:start', ({ request }) => {
    if (new URL(request.url).pathname === '/api/v1/books' && request.method === 'GET') n += 1
  })
  return () => n
}

function touch(type: 'touchstart' | 'touchmove' | 'touchend', y = 0) {
  const e = new Event(type, { bubbles: true })
  Object.defineProperty(e, 'touches', { value: type === 'touchend' ? [] : [{ clientX: 100, clientY: y }] })
  act(() => {
    document.body.dispatchEvent(e)
  })
}

/** The pull handler arrives in its own chunk: wait until it is listening. */
async function pullReady() {
  await screen.findByRole('heading', { level: 1, name: '我的旅书' })
  await waitFor(() => expect(document.querySelector('[data-pull-refresh]')).not.toBeNull())
}

function setStandalone(on: boolean) {
  Object.defineProperty(window.navigator, 'standalone', { value: on, configurable: true })
}

afterEach(() => {
  server.events.removeAllListeners()
  delete (window.navigator as { standalone?: boolean }).standalone
})

describe('pull to refresh (home-screen app)', () => {
  beforeEach(() => setStandalone(true))

  it('fetches the page again after a pull down from the top', async () => {
    renderApp('/')
    await pullReady()
    const lists = countBookLists()

    touch('touchstart', 100)
    touch('touchmove', 140)
    expect(screen.getByText('下拉刷新')).toBeInTheDocument()
    touch('touchmove', 300)
    expect(screen.getByText('松开刷新')).toBeInTheDocument()
    touch('touchend')

    expect(screen.getByText('正在刷新…')).toBeInTheDocument()
    await waitFor(() => expect(lists()).toBe(1))
    await waitFor(() => expect(screen.queryByText('正在刷新…')).not.toBeInTheDocument())
  })

  it('does nothing for a short pull', async () => {
    renderApp('/')
    await pullReady()
    const lists = countBookLists()

    touch('touchstart', 100)
    touch('touchmove', 150)
    touch('touchend')

    expect(screen.queryByText('正在刷新…')).not.toBeInTheDocument()
    await new Promise((r) => setTimeout(r, 50))
    expect(lists()).toBe(0)
  })

  it('is not there in a browser tab, which has its own reload', async () => {
    setStandalone(false)
    renderApp('/')
    await screen.findByRole('heading', { level: 1, name: '我的旅书' })
    touch('touchstart', 100)
    touch('touchmove', 300)
    expect(screen.queryByText('松开刷新')).not.toBeInTheDocument()
  })
})

describe('coming back to the app', () => {
  it('fetches data that has gone stale while it was in the background', async () => {
    renderApp('/')
    await screen.findByRole('heading', { level: 1, name: '我的旅书' })
    const lists = countBookLists()

    const later = Date.now() + 60_000
    vi.spyOn(Date, 'now').mockReturnValue(later)
    act(() => {
      window.dispatchEvent(new Event('visibilitychange'))
    })

    await waitFor(() => expect(lists()).toBe(1))
  })
})
