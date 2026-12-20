import { QueryClient } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CACHE_KEY, CACHE_MAX_AGE, createLocalCache } from './localCache'
import { memoryStore, type KeyValueStore } from './store'

const ME_A = { id: 'person-a', name: '阿树', csrf_token: 'secret-a' }
const ME_B = { id: 'person-b', name: '小禾', csrf_token: 'secret-b' }
const BOOK = ['book', 'b1'] as const

interface Stored {
  buster: string
  timestamp: number
  clientState: { queries: { queryKey: unknown[]; state: { data: unknown } }[] }
}

function setup(store: KeyValueStore = memoryStore(), buster = 'build-1') {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity, retry: false } } })
  const onForget = vi.fn()
  const cache = createLocalCache({ client, store, buster, onForget })
  return { client, cache, store, onForget }
}

/** A launch that finds A's answers (written by an earlier launch) in `store`. */
async function writtenByA(store = memoryStore(), buster = 'build-1') {
  const first = setup(store, buster)
  await first.cache.restore(100)
  const stop = first.cache.start()
  first.client.setQueryData(['me'], ME_A)
  first.client.setQueryData(BOOK, { title: '示例之旅' })
  await first.cache.flush()
  stop()
  return store
}

const keysIn = (s: unknown) => (s as Stored).clientState.queries.map((q) => q.queryKey)

afterEach(() => vi.useRealTimers())

describe('local cache', () => {
  it('keeps answers for the next launch, without the CSRF token', async () => {
    const store = await writtenByA()
    const stored = (await store.get(CACHE_KEY)) as Stored
    expect(keysIn(stored)).toEqual([['me'], [...BOOK]])
    expect(stored.clientState.queries[0]!.state.data).toEqual({ id: 'person-a', name: '阿树' })
    expect(JSON.stringify(stored)).not.toContain('secret-a')

    const next = setup(store)
    await next.cache.restore(100)
    expect(next.client.getQueryData(BOOK)).toEqual({ title: '示例之旅' })
  })

  it('never stores the public page, attachments, invite or share links, or AI connections', async () => {
    const { client, cache, store } = setup()
    await cache.restore(100)
    cache.start()
    client.setQueryData(['me'], ME_A)
    for (const key of [
      ['public-book', 'token'],
      ['book', 'b1', 'attachments', 'inbox'],
      ['book', 'b1', 'attachments', 'file', '/thumb'],
      ['book', 'b1', 'invite'],
      ['book', 'b1', 'share'],
      ['me', 'ai-connections'],
      ['invite', 'token'],
    ]) {
      client.setQueryData(key, { secret: true })
    }
    client.setQueryData(['book', 'b1', 'ledger', 'balances'], { ok: true })
    await cache.flush()
    expect(keysIn(await store.get(CACHE_KEY))).toEqual([['me'], ['book', 'b1', 'ledger', 'balances']])
  })

  it('stores nothing until someone is logged in', async () => {
    const { client, cache, store } = setup()
    await cache.restore(100)
    cache.start()
    client.setQueryData(BOOK, { title: '示例之旅' })
    client.setQueryData(['me'], null)
    await cache.flush()
    expect(await store.get(CACHE_KEY)).toBeUndefined()
  })

  it('drops a copy written by another version of the app', async () => {
    const store = await writtenByA(memoryStore(), 'build-1')
    const next = setup(store, 'build-2')
    await next.cache.restore(100)
    expect(next.client.getQueryData(BOOK)).toBeUndefined()
    expect(await store.get(CACHE_KEY)).toBeUndefined()
  })

  it('drops a copy older than a week', async () => {
    const store = await writtenByA()
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(Date.now() + CACHE_MAX_AGE + 1000)
    const next = setup(store)
    await next.cache.restore(100)
    expect(next.client.getQueryData(BOOK)).toBeUndefined()
  })

  it('throws everything away the moment the server names someone else', async () => {
    const store = await writtenByA()
    const next = setup(store)
    await next.cache.restore(100)
    next.cache.start()
    expect(next.client.getQueryData(BOOK)).toEqual({ title: '示例之旅' })

    next.client.setQueryData(['me'], ME_B)
    expect(next.client.getQueryData(BOOK)).toBeUndefined()
    expect(next.onForget).toHaveBeenCalledTimes(1)
    await vi.waitFor(async () => expect(await store.get(CACHE_KEY)).toBeUndefined())

    // B's own answers are kept from now on, under B.
    next.client.setQueryData(BOOK, { title: 'B 的书' })
    await next.cache.flush()
    const stored = (await store.get(CACHE_KEY)) as Stored
    expect(stored.clientState.queries.find((q) => q.queryKey[0] === 'me')!.state.data).toMatchObject({ id: 'person-b' })
    expect(JSON.stringify(stored)).not.toContain('示例之旅')
  })

  it('throws everything away on logout (nobody logged in)', async () => {
    const store = await writtenByA()
    const next = setup(store)
    await next.cache.restore(100)
    next.cache.start()
    next.client.setQueryData(['me'], null)
    expect(next.client.getQueryData(BOOK)).toBeUndefined()
    expect(next.onForget).toHaveBeenCalled()
    await next.cache.flush()
    expect(await store.get(CACHE_KEY)).toBeUndefined()
  })

  it('keeps the copy when the same person is confirmed', async () => {
    const store = await writtenByA()
    const next = setup(store)
    await next.cache.restore(100)
    next.cache.start()
    next.client.setQueryData(['me'], { ...ME_A, csrf_token: 'fresh' })
    expect(next.client.getQueryData(BOOK)).toEqual({ title: '示例之旅' })
    expect(next.onForget).not.toHaveBeenCalled()
  })

  it('falls back to no copy when storage is full or broken', async () => {
    const broken: KeyValueStore = {
      get: () => Promise.reject(new Error('gone')),
      set: () => Promise.reject(new DOMException('full', 'QuotaExceededError')),
      remove: vi.fn(() => Promise.resolve()),
    }
    const { client, cache } = setup(broken)
    await expect(cache.restore(100)).resolves.toBeUndefined()
    cache.start()
    client.setQueryData(['me'], ME_A)
    await expect(cache.flush()).resolves.toBeUndefined()
    expect(broken.remove).toHaveBeenCalledWith(CACHE_KEY)
  })

  it('starts without the copy when storage is too slow, and ignores it when it arrives late', async () => {
    const store = await writtenByA()
    let release: () => void = () => undefined
    const slow: KeyValueStore = {
      ...store,
      get: (key) => new Promise((r) => (release = () => r(store.get(key)))),
    }
    const next = setup(slow)
    await next.cache.restore(10)
    release()
    await new Promise((r) => setTimeout(r, 0))
    expect(next.client.getQueryData(BOOK)).toBeUndefined()
  })
})
