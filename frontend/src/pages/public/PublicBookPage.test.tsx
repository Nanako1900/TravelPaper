import { screen, within } from '@testing-library/react'
import { http } from 'msw'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE_BOOK } from '@/mocks/fixtures/sampleBook'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { setScenario } from '@/mocks/scenario'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { setViewport } from '@/test/viewport'

const path = routes.publicBook(SAMPLE_BOOK.shareToken)
const share = () => {
  const s = db.shares.get(SAMPLE.bookId)
  if (!s) throw new Error('fixture share')
  return s
}

/** Every request the page makes; the test fails on anything but the public endpoint. */
let requests: string[] = []
const record = ({ request }: { request: Request }) => {
  requests.push(new URL(request.url).pathname)
}

describe('PublicBookPage', () => {
  beforeEach(() => {
    requests = []
    server.events.on('request:start', record)
  })
  afterEach(() => {
    server.events.removeListener('request:start', record)
  })

  const onlyPublic = (token: string) =>
    expect(requests.every((p) => p === `/api/v1/public/books/${token}`) && requests.length > 0).toBe(true)

  it('shows the book without login or app chrome, and asks only the public endpoint', async () => {
    db.loggedIn = false
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '示例之旅' })).toBeInTheDocument()
    expect(screen.getByRole('region', { name: /^第 1 天/ })).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: '主导航' })).not.toBeInTheDocument()
    expect(screen.queryByRole('group', { name: '旅书的操作' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '写我的手记' })).not.toBeInTheDocument()
    expect(document.head.querySelector('meta[name="robots"]')).toHaveAttribute('content', 'noindex, nofollow')
    onlyPublic(SAMPLE_BOOK.shareToken)
  })

  it('withholds stay names, journals and the original by default', async () => {
    renderApp(path)
    const day1 = await screen.findByRole('region', { name: /^第 1 天/ })
    expect(within(day1).getByRole('heading', { name: /^住处（没有公开）/ })).toBeInTheDocument()
    expect(screen.queryByText('河畔旅舍')).not.toBeInTheDocument()
    expect(screen.queryByText(/车晚了十分钟/)).not.toBeInTheDocument()
    expect(screen.queryByText('原文')).not.toBeInTheDocument()
    expect(screen.getAllByText('没有公开').length).toBeGreaterThan(0)
    expect(screen.getByRole('heading', { name: '留意' })).toBeInTheDocument()
    onlyPublic(SAMPLE_BOOK.shareToken)
  })

  it('shows what the travellers chose to share', async () => {
    share().include = { stay_names: true, journals: false, ledger: true, tax_refunds: false }
    setViewport(1280)
    renderApp(path)
    const day1 = await screen.findByRole('region', { name: /^第 1 天/ })
    expect(within(day1).getByRole('heading', { name: /^入住河畔旅舍/ })).toBeInTheDocument()
    // 手记 never go out (openapi PublicDay.journals is always empty).
    expect(within(day1).queryByRole('article', { name: '小禾的手记' })).not.toBeInTheDocument()
    expect(screen.getByRole('region', { name: '花了多少' })).toHaveTextContent('人均')
  })

  it('looks the same for a link that was turned off and one that never existed', async () => {
    share().enabled = false
    const off = renderApp(path)
    expect(await screen.findByRole('heading', { level: 1, name: '这个链接打不开' })).toBeInTheDocument()
    const offHtml = off.container.innerHTML
    off.unmount()
    renderApp(routes.publicBook('never-existed'))
    expect(await screen.findByRole('heading', { level: 1, name: '这个链接打不开' })).toBeInTheDocument()
    expect(document.body.querySelector('main')?.outerHTML).toBe(
      new DOMParser().parseFromString(offHtml, 'text/html').querySelector('main')?.outerHTML,
    )
    expect(document.head.querySelector('meta[name="robots"]')).toHaveAttribute('content', 'noindex, nofollow')
    expect(requests.every((p) => p.startsWith('/api/v1/public/books/'))).toBe(true)
  })

  it('offers retry when the server fails', async () => {
    setScenario('error')
    renderApp(path)
    const alert = await screen.findByRole('alert')
    expect(within(alert).getByRole('button', { name: '重试' })).toBeInTheDocument()
    onlyPublic(SAMPLE_BOOK.shareToken)
  })

  it('says in plain words when the link was opened too often (429)', async () => {
    server.use(http.get(api('/public/books/:token'), () => apiError('rate_limited')))
    renderApp(path)
    expect(await screen.findByRole('alert')).toHaveTextContent('打开得太频繁了，等一分钟再刷新。')
    expect(screen.queryByRole('button', { name: '重试' })).not.toBeInTheDocument()
  })

  it('shows our own 配图 straight from the address the server gives, with no source under it', async () => {
    const photo = db.attachments.find((a) => a.id === A.day1Photo)
    if (!photo) throw new Error('fixture photo')
    photo.photo = { origin: 'own', source_name: '小禾', source_url: null }
    const { container } = renderApp(path)
    const day1 = await screen.findByRole('region', { name: /^第 1 天/ })
    const srcs = [...container.querySelectorAll('img')].map((i) => i.getAttribute('src'))
    expect(srcs).toContain(`/api/v1/public/books/${SAMPLE_BOOK.shareToken}/photos/${A.day1Photo}`)
    expect(within(day1).queryByText(/来源：/)).not.toBeInTheDocument()
  })

  it('leaves no empty box where a picture from elsewhere was not shared', async () => {
    // The fixture's day-1 picture is from a website: the link never carries it.
    const { container } = renderApp(path)
    const day1 = await screen.findByRole('region', { name: /^第 1 天/ })
    const srcs = [...container.querySelectorAll('img')].map((i) => i.getAttribute('src'))
    expect(srcs.some((s) => s?.includes(A.day1Photo))).toBe(false)
    expect(day1.querySelector('figure')).toBeNull()
  })
})
