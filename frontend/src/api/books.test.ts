import { QueryObserver } from '@tanstack/react-query'
import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { server } from '@/mocks/server'
import { booksQuery, readBooksAgain } from './books'

const OLD = ['示例之旅']
const NEW = ['示例之旅', '示例之旅（新）']

/** GET /books, each one waiting for its own answer, in the order they were sent. */
function holdReads() {
  const waiting: ((titles: string[]) => void)[] = []
  server.use(
    http.get('*/api/v1/books', async () => {
      const titles = await new Promise<string[]>((resolve) => waiting.push(resolve))
      return HttpResponse.json({ items: titles.map((title) => ({ id: title, title })), next_cursor: null })
    }),
  )
  return {
    sent: (n: number) => vi.waitFor(() => expect(waiting).toHaveLength(n)),
    answer: (n: number, titles: string[]) => waiting[n - 1]?.(titles),
  }
}

function setup() {
  const qc = createQueryClient()
  const titles = () => qc.getQueryData(booksQuery().queryKey)?.items.map((b) => b.title)
  return { qc, titles, ...holdReads() }
}
const titlesOf = async (read: ReturnType<typeof readBooksAgain>) => (await read).map((b) => b.title)

describe('readBooksAgain — the read that began last wins', () => {
  it('keeps the list a later read already brought', async () => {
    const { qc, titles, sent, answer } = setup()
    const again = readBooksAgain(qc)
    await sent(1)
    const later = qc.fetchQuery(booksQuery())
    await sent(2)
    answer(2, NEW)
    await later
    answer(1, OLD)
    expect(await titlesOf(again)).toEqual(NEW)
    expect(titles()).toEqual(NEW)
  })

  it('lets a later read that is still on its way finish', async () => {
    const { qc, titles, sent, answer } = setup()
    const again = readBooksAgain(qc)
    await sent(1)
    const later = qc.fetchQuery(booksQuery()).catch(() => undefined)
    await sent(2)
    answer(1, OLD)
    expect(await titlesOf(again)).toEqual(OLD)
    answer(2, NEW)
    await later
    expect(titles()).toEqual(NEW)
  })

  it('still has the list read again by the next page when it went out of date meanwhile', async () => {
    const { qc, sent, answer } = setup()
    const again = readBooksAgain(qc)
    await sent(1)
    qc.setQueryData(booksQuery().queryKey, { items: [], next_cursor: null }, { updatedAt: 1 })
    // A book was opened on a page that does not show the list.
    await qc.invalidateQueries({ queryKey: booksQuery().queryKey })
    answer(1, OLD)
    expect(await titlesOf(again)).toEqual(OLD)
    expect(qc.getQueryState(booksQuery().queryKey)?.isInvalidated).toBe(true)
  })

  it('is not overwritten by a read that began earlier', async () => {
    const { qc, titles, sent, answer } = setup()
    const earlier = qc.fetchQuery(booksQuery()).catch(() => undefined)
    await sent(1)
    const again = readBooksAgain(qc)
    await sent(2)
    answer(2, NEW)
    expect(await titlesOf(again)).toEqual(NEW)
    answer(1, OLD)
    await earlier
    expect(titles()).toEqual(NEW)
  })

  it.each([
    ['first', [1, 2]],
    ['last', [2, 1]],
  ])('of two at once, the one that began first and answers %s does not win', async (_when, order) => {
    const { qc, titles, sent, answer } = setup()
    const first = readBooksAgain(qc)
    await sent(1)
    await new Promise((resolve) => setTimeout(resolve, 5))
    const second = readBooksAgain(qc)
    await sent(2)
    for (const n of order) {
      answer(n, n === 1 ? OLD : NEW)
      await (n === 1 ? first : second)
    }
    expect(await titlesOf(second)).toEqual(NEW)
    expect(titles()).toEqual(NEW)
  })
})

describe('readBooksAgain — without a network', () => {
  it('says so at once, and leaves the list as it was', async () => {
    const qc = createQueryClient()
    await qc.fetchQuery(booksQuery())
    const before = qc.getQueryState(booksQuery().queryKey)
    server.use(http.get('*/api/v1/books', () => HttpResponse.error()))
    await expect(readBooksAgain(qc)).rejects.toMatchObject({ code: 'network' })
    expect(qc.getQueryState(booksQuery().queryKey)).toEqual(before)
  })

  it('does not leave a page without its first list when it stopped that read', async () => {
    const { qc, titles, sent, answer } = setup()
    const page = new QueryObserver(qc, booksQuery())
    const leave = page.subscribe(() => undefined)
    await sent(1)
    server.use(http.get('*/api/v1/books', () => HttpResponse.error(), { once: true }))
    await expect(readBooksAgain(qc)).rejects.toMatchObject({ code: 'network' })
    await sent(2)
    answer(2, NEW)
    await vi.waitFor(() => expect(titles()).toEqual(NEW))
    leave()
  })
})
