import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import { ageText, freshnessOf } from './freshness'
import { shouldPersistKey } from './policy'

const START = 1_000_000_000

function watched(client: QueryClient, key: string[], data: unknown, updatedAt: number) {
  client.setQueryData(key, data, { updatedAt })
  const observer = new QueryObserver(client, { queryKey: key, enabled: false })
  observer.subscribe(() => undefined)
  return client.getQueryCache().find({ queryKey: key })!
}

describe('freshness of what is on screen', () => {
  it('says nothing when everything on screen was fetched in this launch', () => {
    const client = new QueryClient()
    watched(client, ['a'], 1, START + 10)
    expect(freshnessOf(client.getQueryCache().getAll(), START)).toBeNull()
  })

  it('says "refreshing" with the oldest time while last launch\'s answers are fetched again', () => {
    const client = new QueryClient()
    const q = watched(client, ['a'], 1, START - 60_000)
    watched(client, ['b'], 1, START - 5_000)
    q.setState({ fetchStatus: 'fetching' })
    expect(freshnessOf(client.getQueryCache().getAll(), START)).toEqual({ kind: 'refreshing', since: START - 60_000 })
  })

  it('says "offline" when that fetch failed or waits for the network', () => {
    const client = new QueryClient()
    const q = watched(client, ['a'], 1, START - 60_000)
    q.setState({ fetchStatus: 'paused' })
    expect(freshnessOf(client.getQueryCache().getAll(), START)?.kind).toBe('offline')
  })

  it('says "offline" while a fetch that got no answer waits to try again', () => {
    const client = new QueryClient()
    const q = watched(client, ['a'], 1, START - 60_000)
    q.setState({ fetchStatus: 'fetching', fetchFailureCount: 2 })
    expect(freshnessOf(client.getQueryCache().getAll(), START)?.kind).toBe('offline')
  })

  it('ignores a query that failed without ever having an answer', () => {
    const client = new QueryClient()
    const q = watched(client, ['a'], 1, START - 60_000)
    // As after a 404: no data was ever kept, only the error.
    q.setState({ data: undefined, dataUpdatedAt: 0, status: 'error', error: new Error('not found') })
    expect(freshnessOf(client.getQueryCache().getAll(), START)).toBeNull()
  })

  it('ignores answers no page is showing', () => {
    const client = new QueryClient()
    client.setQueryData(['a'], 1, { updatedAt: START - 60_000 })
    client
      .getQueryCache()
      .find({ queryKey: ['a'] })!
      .setState({ fetchStatus: 'fetching' })
    expect(freshnessOf(client.getQueryCache().getAll(), START)).toBeNull()
  })

  it('words the age', () => {
    expect(ageText(START, START + 20_000)).toBe('刚才')
    expect(ageText(START, START + 5 * 60_000)).toBe(' 5 分钟前')
    expect(ageText(START, START + 3 * 3_600_000)).toBe(' 3 小时前')
    expect(ageText(START, START + 50 * 3_600_000)).toBe(' 2 天前')
  })
})

describe('what is kept on this device', () => {
  it.each([
    [['me'], true],
    [['me', 'attention'], true],
    [['books'], true],
    [['book', 'b'], true],
    [['book', 'b', 'day', '2027-03-02'], true],
    [['book', 'b', 'bookings'], true],
    [['book', 'b', 'ledger', 'expenses', {}, 'pages'], true],
    [['book', 'b', 'changes', 'feed'], true],
    [['book', 'b', 'pages'], true],
    [['book', 'b', 'journal', '2027-03-02'], true],
    [['me', 'ai-connections'], false],
    [['public-book', 't'], false],
    [['invite', 't'], false],
    [['book', 'b', 'invite'], false],
    [['book', 'b', 'share'], false],
    [['book', 'b', 'attachments', 'inbox'], false],
    [['book', 'b', 'attachments', 'one', 'x'], false],
    [['book', 'b', 'trash'], false],
    [['book', 'b', 'compare', {}], false],
    [['book', 'b', 'changes', 'set', 'cs'], false],
    [['book', 'b', 'album', 'summary'], true],
    [['book', 'b', 'album', 'photos', { date: '2027-03-02' }], true],
    [['book', 'b', 'album', 'mine', 'uploading'], false],
    [['book', 'b', 'album', 'mine', 'deleted'], false],
    // A hint worked out from the day: refetched when online, not shown offline.
    [['book', 'b', 'completeness', '2027-03-02'], false],
    // Only to find an item's day from a 提醒; the day itself is kept.
    [['book', 'b', 'item', 'i'], false],
  ])('%j → %s', (key, kept) => {
    expect(shouldPersistKey(key)).toBe(kept)
  })
})
