import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { db, findBook, viewBook } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { setViewport } from '@/test/viewport'

const path = routes.book(SAMPLE.bookId)
const fail = (): never => {
  throw new Error('fixture book')
}
const daySection = (n: number) => screen.getByRole('region', { name: new RegExp(`^第 ${n} 天`) })

describe('ReaderPage', () => {
  afterEach(() => vi.restoreAllMocks())

  it('reads like a book: cover, contents, overview, days, pinned pages, journals, free pages', async () => {
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
    expect(screen.getByText('雾川 → 星原')).toBeInTheDocument()
    expect(screen.getByText(/5 天 4 晚/)).toBeInTheDocument()
    const since = viewBook(findBook(SAMPLE.bookId) ?? fail()).baseline?.changes_since
    expect(screen.getByText(new RegExp(`之后改了 ${since} 处`))).toBeInTheDocument()

    const toc = screen.getByRole('navigation', { name: '目录' })
    expect(within(toc).getByRole('link', { name: /第 1 天/ })).toHaveAttribute('href', `#day-${tripDay(0)}`)
    expect(within(toc).getByRole('link', { name: '留意' })).toBeInTheDocument()

    const day1 = daySection(1)
    expect(within(day1).getByRole('heading', { name: /^到雾川站/ })).toBeInTheDocument()
    expect(within(day1).getByText('出站后走东口')).toBeInTheDocument()
    expect(within(day1).getByRole('article', { name: '小禾的手记' })).toHaveTextContent('车晚了十分钟')
    expect(within(day1).getByRole('article', { name: '阿树的手记' })).toHaveTextContent('记得')
    expect(within(day1).getByRole('link', { name: '改我的手记' })).toHaveAttribute(
      'href',
      routes.journal(SAMPLE.bookId, tripDay(0)),
    )

    // "下雨怎么办" hangs on day 4; "留意" is a free page.
    expect(within(daySection(4)).getByRole('heading', { name: '下雨怎么办' })).toBeInTheDocument()
    const pages = screen.getByRole('region', { name: '自由页面' })
    expect(within(pages).getByRole('heading', { name: '留意' })).toBeInTheDocument()
    expect(within(pages).getByRole('cell', { name: '退税单' })).toBeInTheDocument()
    expect(within(pages).queryByRole('heading', { name: '下雨怎么办' })).not.toBeInTheDocument()
    expect(within(daySection(2)).getByRole('link', { name: '写我的手记' })).toBeInTheDocument()
  })

  it('works at desktop width too', async () => {
    setViewport(1280)
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /旅书/ })).toHaveAttribute('aria-current', 'page')
  })

  it('shows a script in a page body as text and runs nothing', async () => {
    const page = db.pages[0]
    if (!page) throw new Error('fixture')
    page.body_md = '<script>window.__pwned = 1</script> <img src=x onerror="window.__pwned = 2">'
    const { container } = renderApp(path)
    await screen.findByRole('heading', { level: 1, name: '示例之旅' })
    expect(screen.getByText(/<script>window.__pwned = 1<\/script>/)).toBeInTheDocument()
    expect(container.querySelector('script, [onerror]')).toBeNull()
    expect((window as Window & { __pwned?: number }).__pwned).toBeUndefined()
  })

  it('shows a skeleton while loading, then an error with retry', async () => {
    let fail = true
    server.use(
      http.get('*/api/v1/books/:bookId/pages', () =>
        fail
          ? HttpResponse.json({ error: { code: 'internal', message: 'internal', details: {} } }, { status: 500 })
          : undefined,
      ),
    )
    const { user } = renderApp(path)
    expect((await screen.findAllByRole('status')).some((el) => el.getAttribute('aria-busy') === 'true')).toBe(true)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题')
    fail = false
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
  })

  it('says the book is empty and offers both ways in', async () => {
    db.items = []
    db.pages = []
    db.journals = []
    const { user, router } = renderApp(path)
    expect(await screen.findByText(/这本书还空着/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '加一项' }))
    await waitFor(() => expect(router.state.location.pathname).toMatch(/\/days$|\/days\/\d/))
  })

  it('hides the write links on an archived book', async () => {
    const book = db.books[0]
    if (!book) throw new Error('fixture')
    book.archived = true
    renderApp(path)
    await screen.findByRole('heading', { level: 1, name: '示例之旅' })
    expect(screen.queryByRole('link', { name: '写我的手记' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '改我的手记' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '改第 1 天的行程' })).not.toBeInTheDocument()
    expect(screen.getByText('这本书已归档，只能看，不能改。')).toBeInTheDocument()
  })

  it('shows a day’s 配图 with its source, read with the session', async () => {
    renderApp(path)
    const day = await screen.findByRole('region', { name: /第 1 天/ })
    expect(await within(day).findByRole('img', { name: '到雾川' })).toHaveAttribute(
      'src',
      expect.stringMatching(/^blob:/),
    )
    expect(within(day).getByRole('link', { name: '雾川观光协会' })).toHaveAttribute(
      'href',
      'https://example.org/wuchuan',
    )
  })

  it('exports Markdown as a download', async () => {
    const created = vi.fn((b: Blob) => (b.size > 0 ? 'blob:export' : ''))
    URL.createObjectURL = created
    URL.revokeObjectURL = vi.fn()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '导出' }))
    const sheet = await screen.findByRole('dialog', { name: '导出' })
    await user.click(within(sheet).getByRole('button', { name: 'Markdown（给人读）' }))
    expect(await screen.findByText('已导出 示例之旅.md')).toBeInTheDocument()
    expect(click).toHaveBeenCalledTimes(1)
    // The reader's pictures are blobs too: the download is the Markdown one.
    const blob = created.mock.calls.map((c) => c[0]).find((b) => b.type.startsWith('text/markdown'))
    const text = await blob?.text()
    expect(text).toContain('# 示例之旅')
    expect(text).toContain('到雾川站')
    // Someone else's personal expense is not in any export; Markdown has no ledger at all.
    expect(text).not.toContain('雾川百货的外套')
  })

  it('says so when an export fails', async () => {
    server.use(
      http.get('*/api/v1/books/:bookId/export', () =>
        HttpResponse.json({ error: { code: 'internal', message: 'internal', details: {} } }, { status: 500 }),
      ),
    )
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '导出' }))
    const sheet = await screen.findByRole('dialog', { name: '导出' })
    await user.click(within(sheet).getByRole('button', { name: '完整数据包' }))
    expect(await within(sheet).findByRole('alert')).toHaveTextContent('服务器出了点问题')
  })
})
