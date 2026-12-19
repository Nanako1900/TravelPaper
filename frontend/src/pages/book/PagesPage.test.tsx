import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_BOOK } from '@/mocks/fixtures/sampleBook'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { formatDayLabel } from '@/lib/time'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'

const path = routes.bookPages(SAMPLE.bookId)
const stored = (id: string) => db.pages.find((p) => p.id === id)
const titles = () =>
  within(screen.getByRole('list', { name: '页面列表' }))
    .getAllByRole('heading', { level: 2 })
    .map((h) => h.textContent)

describe('PagesPage', () => {
  it('lists pages in order with who changed them last', async () => {
    renderApp(path)
    expect(await screen.findByRole('heading', { level: 2, name: '留意' })).toBeInTheDocument()
    expect(titles()).toEqual(['留意', '带什么', '下雨怎么办', '原文'])
    expect(screen.getByText(`挂在 ${formatDayLabel(tripDay(3))}`)).toBeInTheDocument()
    expect(screen.getAllByText(/小禾 在 .* 改过/).length).toBeGreaterThan(0)
  })

  it('adds a page pinned to a day, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByRole('heading', { level: 2, name: '留意' })
    await user.click(screen.getByRole('button', { name: '加一页' }))
    const sheet = await screen.findByRole('dialog', { name: '加一页' })
    await user.click(within(sheet).getByRole('button', { name: '加上' }))
    expect(await within(sheet).findByText('写一个标题')).toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('标题'), '买什么')
    await user.type(within(sheet).getByLabelText('正文'), '- 点心')
    await user.selectOptions(within(sheet).getByLabelText('挂到哪一天'), tripDay(4))
    await user.click(within(sheet).getByRole('button', { name: '预览' }))
    expect(within(sheet).getByRole('listitem')).toHaveTextContent('点心')
    await user.click(within(sheet).getByRole('button', { name: '加上' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByRole('heading', { level: 2, name: '买什么' })).toBeInTheDocument()
    expect(titles().at(-1)).toBe('买什么')
    expect(db.pages.find((p) => p.title === '买什么')).toMatchObject({ pinned_date: tripDay(4), kind: 'page' })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(screen.queryByRole('heading', { level: 2, name: '买什么' })).not.toBeInTheDocument())
    expect(db.pages.some((p) => p.title === '买什么')).toBe(false)
  })

  it('edits a page with If-Match, then undoes the edit', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '改「带什么」' }))
    const sheet = await screen.findByRole('dialog', { name: '改这一页' })
    const title = within(sheet).getByLabelText('标题')
    await user.clear(title)
    await user.type(title, '行李')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('heading', { level: 2, name: '行李' })).toBeInTheDocument()
    expect(stored(SAMPLE_BOOK.pages.packing)).toMatchObject({ title: '行李', version: 2 })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('heading', { level: 2, name: '带什么' })).toBeInTheDocument()
  })

  it('shows who changed it on a conflict, and can keep mine', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '改「带什么」' }))
    const page = stored(SAMPLE_BOOK.pages.packing)
    if (!page) throw new Error('fixture')
    Object.assign(page, { version: 2, body_md: '1. 雨衣', updated_by_member_id: SAMPLE.members.he })

    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText('标题'), '（两人）')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(stored(SAMPLE_BOOK.pages.packing)?.title).toBe('带什么（两人）'))
    // Only my field went back in; 小禾's body stays.
    expect(stored(SAMPLE_BOOK.pages.packing)?.body_md).toBe('1. 雨衣')
  })

  it('moves a page up, then undoes the move', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '上移「带什么」' }))
    await waitFor(() => expect(titles()).toEqual(['带什么', '留意', '下雨怎么办', '原文']))
    expect(screen.getByRole('button', { name: '上移「带什么」' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(titles()).toEqual(['留意', '带什么', '下雨怎么办', '原文']))
  })

  it('deletes a page into the trash, then undoes it', async () => {
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '删除「留意」' }))
    await waitFor(() => expect(screen.queryByRole('heading', { level: 2, name: '留意' })).not.toBeInTheDocument())
    expect(screen.getByText('已删除')).toBeInTheDocument()
    expect(db.trash.some((t) => t.value.id === SAMPLE_BOOK.pages.notes)).toBe(true)
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('heading', { level: 2, name: '留意' })).toBeInTheDocument()
  })

  it('offers both ways in when there are no pages', async () => {
    db.pages = []
    const { user } = renderApp(path)
    expect(await screen.findByText('还没有自由页面。')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '加一项' }))
    expect(await screen.findByRole('dialog', { name: '加一页' })).toBeInTheDocument()
  })

  it('is read-only on an archived book', async () => {
    const book = db.books[0]
    if (!book) throw new Error('fixture')
    book.archived = true
    renderApp(path)
    await screen.findByRole('heading', { level: 2, name: '留意' })
    expect(screen.queryByRole('button', { name: '加一页' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '改「留意」' })).not.toBeInTheDocument()
  })
})
