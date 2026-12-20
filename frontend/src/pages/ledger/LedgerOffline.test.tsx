import { act, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { setOutboxStore, memoryOutboxStore } from '@/features/outbox/store'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'
import { emptyLedger, openAddSheet } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)

/** The browser loses (or finds) the network: navigator.onLine and the events pages listen to. */
function network(on: boolean) {
  vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(on)
  act(() => {
    window.dispatchEvent(new Event(on ? 'online' : 'offline'))
  })
}

let store: ReturnType<typeof memoryOutboxStore>
beforeEach(() => {
  emptyLedger()
  store = memoryOutboxStore()
  setOutboxStore(store)
})
afterEach(() => {
  setOutboxStore(undefined)
  // TanStack's online state is global: leave it online for the next test.
  window.dispatchEvent(new Event('online'))
})

async function recordOffline(user: ReturnType<typeof renderApp>['user'], amount: string) {
  const sheet = await openAddSheet(user)
  await user.type(within(sheet).getByLabelText('金额'), amount)
  await user.click(within(sheet).getByRole('button', { name: '记下' }))
  return sheet
}

describe('记一笔 without a network', () => {
  it('is recorded on the phone at once, shown as 待同步, and sent exactly once when the network is back', async () => {
    const posts: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'POST' && request.url.endsWith('/expenses'))
        posts.push(request.headers.get('Idempotency-Key'))
    })
    const { user } = renderApp(path)
    await waitForPage()
    network(false)

    const sheet = await recordOffline(user, '1200')
    const status = await within(sheet).findByRole('status')
    expect(status).toHaveTextContent('已记下 · 待同步')
    expect(status).toHaveTextContent('JP¥1,200')
    expect(posts).toEqual([])
    expect(db.expenses).toHaveLength(0)
    await user.click(within(sheet).getByRole('button', { name: '完成' }))

    const pending = await screen.findByRole('region', { name: '还没同步' })
    expect(within(pending).getByText('待同步')).toBeInTheDocument()
    expect(within(pending).getByText('JP¥1,200')).toBeInTheDocument()
    expect(screen.getByText(/还有 1 笔没同步，上面的数还没算进去。/)).toBeInTheDocument()
    expect(screen.getByText(/算上它们估计/)).toBeInTheDocument()
    const [queued] = [...store.items.values()]

    network(true)
    await waitFor(() => expect(db.expenses).toHaveLength(1))
    expect(posts).toEqual([queued!.key])
    await waitFor(() => expect(screen.queryByRole('region', { name: '还没同步' })).not.toBeInTheDocument())
    expect(await screen.findByRole('button', { name: '看「其他」' })).toBeInTheDocument()

    // Another reason to sync sends nothing more.
    network(true)
    await new Promise((r) => setTimeout(r, 50))
    expect(posts).toHaveLength(1)
    expect(db.expenses).toHaveLength(1)
  })

  it('撤回这笔 takes it back out of the phone and puts the typed values back', async () => {
    const { user } = renderApp(path)
    await waitForPage()
    network(false)
    const sheet = await recordOffline(user, '800')
    await within(sheet).findByText('已记下 · 待同步')
    await user.click(within(sheet).getByRole('button', { name: '撤回这笔' }))
    await waitFor(() => expect(within(sheet).getByLabelText('金额')).toHaveValue('800'))
    expect(store.items.size).toBe(0)
  })

  it('a refusal on sync keeps it as 没记上 with the reason; it can be discarded', async () => {
    const { user } = renderApp(path)
    await waitForPage()
    network(false)
    const sheet = await recordOffline(user, '500')
    await within(sheet).findByText('已记下 · 待同步')
    await user.click(within(sheet).getByRole('button', { name: '完成' }))
    server.use(http.post(api('/books/:bookId/expenses'), () => apiError('book_archived')))
    network(true)

    const pending = await screen.findByRole('region', { name: '还没同步' })
    await within(pending).findByText('没记上')
    await user.click(within(pending).getByRole('button', { name: /看没同步的一笔/ }))
    const dialog = await screen.findByRole('dialog', { name: '没同步的一笔' })
    expect(dialog).toHaveTextContent('服务器没收下这笔：这本书已归档，只能看，不能改。')
    await user.click(within(dialog).getByRole('button', { name: '丢掉这笔' }))
    await waitFor(() => expect(screen.queryByRole('region', { name: '还没同步' })).not.toBeInTheDocument())
    expect(store.items.size).toBe(0)
    expect(db.expenses).toHaveLength(0)
  })

  it('any other write without a network says it needs one', async () => {
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await waitForPage()
    network(false)
    server.use(http.post(api('/books/:bookId/bookings/:id/claim'), () => HttpResponse.error()))
    await user.click((await screen.findAllByRole('button', { name: '我来订' }))[0]!)
    expect(await screen.findByText('没有网络，这一步需要联网。')).toBeInTheDocument()
  })
})

describe('logging out with unsent expenses', () => {
  it('warns how many will be lost, and only throws them away when confirmed', async () => {
    store.items.set('k', {
      key: 'k',
      owner: SAMPLE.userId,
      bookId: SAMPLE.bookId,
      body: {} as never,
      createdAt: 1,
      state: 'failed',
      firstSentAt: null,
      tries: 0,
      nextTryAt: 0,
      error: null,
      receipt: null,
      created: null,
    })
    const { user } = renderApp(routes.home())
    await user.click(await screen.findByRole('button', { name: '退出登录' }))
    const warning = await screen.findByRole('alert')
    expect(warning).toHaveTextContent('还有 1 笔账没同步，退出后会丢失。')
    await user.click(within(warning).getByRole('button', { name: '先不退出' }))
    expect(db.loggedIn).toBe(true)
    await user.click(screen.getByRole('button', { name: '退出登录' }))
    await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: '仍然退出' }))
    await waitFor(() => expect(db.loggedIn).toBe(false))
    await waitFor(() => expect(store.items.size).toBe(0))
  })
})
