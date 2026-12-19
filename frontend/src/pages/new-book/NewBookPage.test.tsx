import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { db } from '@/mocks/db'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'

function setDate(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}

async function openForm() {
  const r = renderApp('/new')
  await screen.findByLabelText('标题')
  return r
}

describe('NewBookPage (/new)', () => {
  it('shows a skeleton while it finds out who is logged in', async () => {
    renderApp('/new')
    expect(screen.getByText('正在加载').closest('[aria-busy]')).toHaveAttribute('aria-busy', 'true')
    expect(await screen.findByLabelText('标题')).toBeInTheDocument()
  })

  it('opens a book with companions, then offers AI first and manual second', async () => {
    const { user, router } = await openForm()
    expect(screen.getByRole('heading', { level: 1, name: '开一本' })).toBeInTheDocument()
    expect(screen.getByLabelText('结算货币')).toHaveValue('JPY')

    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-06')
    expect(screen.getByText('还没写同行人。')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '加一位' }))
    await user.type(screen.getByLabelText('同行人 1'), '小禾')
    await user.click(screen.getByRole('button', { name: '加一位' }))
    await user.type(screen.getByLabelText('同行人 2'), '团团')
    await user.click(screen.getByRole('button', { name: '开一本' }))

    expect(await screen.findByRole('heading', { level: 1, name: '周末小旅行' })).toBeInTheDocument()
    expect(screen.getByText('3/4 – 3/6 · 结算用日元 JPY')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/new')

    const book = db.books.find((b) => b.title === '周末小旅行')
    if (!book) throw new Error('book not created')
    expect(book).toMatchObject({ timezone: 'Asia/Tokyo', local_currency: 'JPY', settle_currency: 'JPY' })
    const names = db.members.filter((m) => m.book_id === book.id).map((m) => [m.name, m.claimed])
    expect(names).toEqual([
      ['阿树', true],
      ['小禾', false],
      ['团团', false],
    ])

    const ways = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
    expect(ways).toEqual(['让你的 AI 来建', '自己手动建'])
    // 阿树's AI is connected, but not to a book that did not exist yet.
    expect(await screen.findByText('你的 AI 还碰不到这本书。')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '去加上这本' })).toHaveAttribute('href', '/me/ai')
    expect(screen.getByText('从空白的 3 天开始，一条一条加。')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '打开空白的行程' })).toHaveAttribute(
      'href',
      `/b/${book.id}/days/2027-03-04`,
    )
    expect(screen.getByRole('link', { name: '进入这本书' })).toHaveAttribute('href', `/b/${book.id}`)
    expect(screen.queryByText(/贴原文/)).not.toBeInTheDocument()
  })

  it('copies a sentence that names the new book', async () => {
    const { user } = await openForm()
    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-04')
    await user.click(screen.getByRole('button', { name: '开一本' }))

    const copyButton = await screen.findByRole('button', { name: '复制这句话' })
    await user.click(copyButton)
    expect(await screen.findByRole('button', { name: '已复制，去发给你的 AI' })).toBeInTheDocument()
    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('《周末小旅行》')
    expect(screen.getByText(copied)).toBeInTheDocument()
  })

  it('says so when copying is not possible', async () => {
    const { user } = await openForm()
    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-05')
    await user.click(screen.getByRole('button', { name: '开一本' }))
    await screen.findByRole('button', { name: '复制这句话' })

    const original = navigator.clipboard.writeText.bind(navigator.clipboard)
    navigator.clipboard.writeText = () => Promise.reject(new Error('denied'))
    try {
      await user.click(screen.getByRole('button', { name: '复制这句话' }))
      expect(await screen.findByText('没能复制。长按上面这句话，自己复制。')).toBeInTheDocument()
    } finally {
      navigator.clipboard.writeText = original
    }
  })

  it('validates the three fields and companion names before sending', async () => {
    const { user } = await openForm()
    await user.click(screen.getByRole('button', { name: '加一位' }))
    await user.click(screen.getByRole('button', { name: '开一本' }))

    expect(await screen.findByText('写一个标题')).toBeInTheDocument()
    expect(screen.getByText('选出发那天')).toBeInTheDocument()
    expect(screen.getByText('选回来那天')).toBeInTheDocument()
    expect(screen.getByText('写一个名字，或者删掉这一行')).toBeInTheDocument()
    expect(screen.getByLabelText('标题')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('标题')).toHaveAccessibleDescription('写一个标题')

    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-02')
    await user.click(screen.getByRole('button', { name: '删掉同行人 1' }))
    await user.click(screen.getByRole('button', { name: '开一本' }))
    expect(await screen.findByText('回来那天不能早于出发那天')).toBeInTheDocument()
    expect(db.books).toHaveLength(1)
  })

  it('rejects the same companion name twice', async () => {
    const { user } = await openForm()
    await user.click(screen.getByRole('button', { name: '加一位' }))
    await user.type(screen.getByLabelText('同行人 1'), '小禾')
    await user.click(screen.getByRole('button', { name: '加一位' }))
    await user.type(screen.getByLabelText('同行人 2'), '小禾')
    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-05')
    await user.click(screen.getByRole('button', { name: '开一本' }))
    expect(await screen.findByText('这个名字已经写过了')).toBeInTheDocument()
    expect(screen.getByLabelText('同行人 2')).toHaveAttribute('aria-invalid', 'true')

    await user.click(screen.getByRole('button', { name: '删掉同行人 2：小禾' }))
    expect(screen.getAllByLabelText(/^同行人 \d$/)).toHaveLength(1)
  })

  it('keeps timezone and local currency under 更多; settle follows local until chosen', async () => {
    const { user } = await openForm()
    const more = screen.getByText('更多')
    expect(screen.getByText('日本（东京时间） · 日元 JPY')).toBeInTheDocument()
    await user.click(more)
    expect(screen.getByLabelText('目的地时区')).toHaveValue('Asia/Tokyo')

    await user.selectOptions(screen.getByLabelText('当地货币'), 'KRW')
    expect(screen.getByLabelText('结算货币')).toHaveValue('KRW')

    await user.selectOptions(screen.getByLabelText('结算货币'), 'CNY')
    await user.selectOptions(screen.getByLabelText('当地货币'), 'THB')
    await user.selectOptions(screen.getByLabelText('目的地时区'), 'Asia/Bangkok')
    expect(screen.getByLabelText('结算货币')).toHaveValue('CNY')

    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-05')
    await user.click(screen.getByRole('button', { name: '开一本' }))
    await screen.findByRole('heading', { level: 1, name: '周末小旅行' })
    expect(db.books.at(-1)).toMatchObject({
      timezone: 'Asia/Bangkok',
      local_currency: 'THB',
      settle_currency: 'CNY',
    })
  })

  it('shows the error in Chinese when the book cannot be opened', async () => {
    server.use(http.post(api('/books'), () => apiError('internal')))
    const { user } = await openForm()
    await user.type(screen.getByLabelText('标题'), '周末小旅行')
    setDate('出发', '2027-03-04')
    setDate('回来', '2027-03-05')
    await user.click(screen.getByRole('button', { name: '开一本' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('服务器出了点问题，过一会儿再试。')
    expect(screen.getByLabelText('标题')).toHaveValue('周末小旅行')
  })

  it('asks a logged-out visitor to log in first and comes back to the form', async () => {
    db.loggedIn = false
    const { user } = renderApp('/new')
    const login = await screen.findByRole('link', { name: '用 Nanako 登录' })
    expect(login).toHaveAttribute('href', '/auth/login?return_to=%2Fnew')

    await user.type(screen.getByLabelText('名字'), '阿树')
    await user.click(screen.getByRole('button', { name: '直接登录' }))
    expect(await screen.findByLabelText('标题')).toBeInTheDocument()
  })

  it('shows an error with retry when the account cannot be loaded', async () => {
    let fail = true
    server.use(http.get(api('/me'), () => (fail ? apiError('internal') : undefined)))
    const { user } = renderApp('/new')
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('服务器出了点问题')
    fail = false
    await user.click(within(alert).getByRole('button', { name: '重试' }))
    await waitFor(() => expect(screen.getByLabelText('标题')).toBeInTheDocument())
  })
})
