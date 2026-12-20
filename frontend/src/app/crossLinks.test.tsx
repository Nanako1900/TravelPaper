/**
 * Links between features built on separate branches: each now leads to a
 * real page, never a placeholder.
 */
import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { db, findBook, viewBook } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { setToday } from '@/test/today'
import { routes } from './paths'

const finalId = () => {
  const book = findBook(SAMPLE.bookId)
  const id = book && viewBook(book).baseline?.snapshot_id
  if (!id) throw new Error('fixture 定稿')
  return id
}

describe('links between features', () => {
  it('旅书 → the comparison with the 定稿, which opens on 历史', async () => {
    const { user, router } = renderApp(routes.book(SAMPLE.bookId))
    const link = await screen.findByRole('link', { name: '看改了什么' })
    expect(link).toHaveAttribute('href', routes.compare(SAMPLE.bookId, { from: finalId() }))
    await user.click(link)
    expect(await screen.findByRole('heading', { level: 1, name: '历史' })).toBeInTheDocument()
    expect(router.state.location.search).toContain(`from=${finalId()}`)
  })

  it('今天 before departure → the comparison too', async () => {
    setToday(tripDay(-3))
    renderApp(routes.today(SAMPLE.bookId))
    const card = await screen.findByRole('region', { name: '和定稿相比' })
    expect(within(card).getByRole('link', { name: '看改了什么' })).toHaveAttribute(
      'href',
      routes.compare(SAMPLE.bookId, { from: finalId() }),
    )
  })

  it('an empty 待整理 → 连接 AI, a real page', async () => {
    db.attachments = db.attachments.filter((a) => a.role !== 'inbox')
    const { user } = renderApp(routes.inbox(SAMPLE.bookId))
    await screen.findByText(/这里放你拍的小票和订单截图/)
    await user.click(screen.getAllByRole('link', { name: '连接 AI' })[0] as HTMLElement)
    expect(await screen.findByRole('heading', { level: 1, name: '连接 AI' })).toBeInTheDocument()
    expect(screen.queryByText(/里程碑/)).not.toBeInTheDocument()
  })

  it('a held-group reminder on 今天 → 动态, at the held groups', async () => {
    const { user, router } = renderApp(routes.today(SAMPLE.bookId))
    const list = await screen.findByRole('region', { name: '和你有关' })
    await user.click(within(list).getByRole('link', { name: '你的 AI 有改动等你确认' }))
    expect(await screen.findByRole('heading', { level: 1, name: '动态' })).toBeInTheDocument()
    expect(router.state.location.hash).toBe('#held')
    expect(await screen.findByRole('region', { name: '等确认' })).toHaveAttribute('id', 'held')
  })
})
