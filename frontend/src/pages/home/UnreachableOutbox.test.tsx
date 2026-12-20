import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { memoryOutboxStore, setOutboxStore, type QueuedExpense } from '@/features/outbox/store'
import { sampleBody } from '@/features/outbox/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'

const GONE = '0195f000-0000-7000-8000-00000000dead'

function queued(key: string, bookId: string, description: string, owner = SAMPLE.userId): QueuedExpense {
  return {
    key,
    owner,
    bookId,
    body: sampleBody(1200, description),
    createdAt: 1,
    state: 'failed',
    firstSentAt: null,
    tries: 1,
    nextTryAt: 0,
    error: { status: 404, code: 'not_found' },
    receipt: null,
    created: null,
  }
}

let store: ReturnType<typeof memoryOutboxStore>
beforeEach(() => {
  store = memoryOutboxStore()
  setOutboxStore(store)
})
afterEach(() => setOutboxStore(undefined))

describe('发不出去的账 on 我的旅书', () => {
  it('lists my unsent expenses of books I can no longer open, each with 丢掉这笔', async () => {
    store.items.set('gone', queued('gone', GONE, '雾川的早饭'))
    store.items.set('live', queued('live', SAMPLE.bookId, '车站便当'))
    store.items.set('theirs', queued('theirs', GONE, '别人的账', 'someone-else'))
    const { user } = renderApp(routes.home())

    const section = await screen.findByRole('region', { name: '发不出去的账' })
    expect(within(section).getByText('雾川的早饭')).toBeInTheDocument()
    expect(within(section).getByText('12/30 · 记在一本打不开的书')).toBeInTheDocument()
    expect(within(section).getByText('JP¥1,200')).toBeInTheDocument()
    // The 示例之旅 is still mine to open (its 账本 handles it), and someone else's are never shown.
    expect(within(section).queryByText('车站便当')).not.toBeInTheDocument()
    expect(within(section).queryByText('别人的账')).not.toBeInTheDocument()

    await user.click(within(section).getByRole('button', { name: '丢掉「雾川的早饭」' }))
    expect(await screen.findByText('已丢掉这笔')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('region', { name: '发不出去的账' })).not.toBeInTheDocument())
    expect([...store.items.keys()].sort()).toEqual(['live', 'theirs'])
  })

  it('names a deleted book I may restore', async () => {
    const book = db.books.find((b) => b.id === SAMPLE.bookId)!
    book.deleted_at = new Date().toISOString()
    store.items.set('deleted', queued('deleted', SAMPLE.bookId, '车站便当'))
    renderApp(routes.home())
    const section = await screen.findByRole('region', { name: '发不出去的账' })
    expect(within(section).getByText('12/30 · 记在示例之旅')).toBeInTheDocument()
  })

  it('shows nothing when every unsent expense belongs to a book I can open', async () => {
    store.items.set('live', queued('live', SAMPLE.bookId, '车站便当'))
    renderApp(routes.home())
    expect(await screen.findByRole('link', { name: /示例之旅/ })).toBeInTheDocument()
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.queryByRole('region', { name: '发不出去的账' })).not.toBeInTheDocument()
  })
})
