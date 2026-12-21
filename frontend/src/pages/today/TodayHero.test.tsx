import { render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Attachment, Book } from '@/api/types'
import { routes } from '@/app/paths'
import { useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { TodaySkeleton } from './TodaySkeleton'

const path = routes.today(SAMPLE.bookId)
const alt = '示例之旅的封面'

/** Give the sample book `n` cover pictures (copies of the day-1 placeholder, from a website), the first one main. */
function seedCover(n: number): string[] {
  const base = db.attachments.find((a) => a.id === A.day1Photo) as Attachment
  const ids = Array.from({ length: n }, (_, i) => {
    const id = `00000000-0000-4000-8000-0000000c0${String(i).padStart(3, '0')}`
    const at = new Date(Date.parse(base.created_at) + (i + 1) * 60_000).toISOString()
    db.attachments.push({
      ...base,
      id,
      created_at: at,
      updated_at: at,
      filename: `cover${i}.png`,
      target: { type: 'book', id: SAMPLE.bookId },
      photo: { origin: 'external', source_name: '星原摄影社', source_url: 'https://example.org/xingyuan' },
      urls: {
        content: `/api/v1/books/${SAMPLE.bookId}/attachments/${id}/content`,
        thumb: `/api/v1/books/${SAMPLE.bookId}/attachments/${id}/thumb`,
      },
    })
    db.files.set(id, db.files.get(A.day1Photo) as never)
    return id
  })
  const book = db.books[0]
  if (book) book.cover_photo_id = ids[0] ?? null
  return ids
}

describe('今天 with a cover', () => {
  useFetchUploads()

  it('draws the cover behind the header, with one 换封面 pill and no photo controls in the page', async () => {
    seedCover(1)
    renderApp(path)
    expect(await screen.findByRole('img', { name: alt })).toHaveClass('tp-hero__img')
    expect(screen.getByTestId('today-hero')).toBeInTheDocument()
    expect(screen.getByRole('banner')).toHaveClass('tp-on-image')
    expect(screen.getByRole('button', { name: '换封面' })).toBeInTheDocument()
    // The headline still comes right after, and the cover's management is out of the page.
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument()
    expect(screen.queryByText('主图')).not.toBeInTheDocument()
    expect(screen.queryByText('来源：阿树拍的')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /删掉第/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '再加一张封面图' })).not.toBeInTheDocument()
  })

  it('keeps 设置 and 邀请 working over the picture', async () => {
    seedCover(1)
    const { user } = renderApp(path)
    await screen.findByRole('button', { name: '换封面' })
    expect(screen.getByRole('link', { name: '这本书的设置' })).toHaveAttribute('href', routes.settings(SAMPLE.bookId))
    await user.click(screen.getByRole('button', { name: '邀请' }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
  })

  it('opens the sheet with the credit and every picture; 设为主图 and 删掉 still work there, with 撤回', async () => {
    const ids = seedCover(2)
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '换封面' }))
    const sheet = await screen.findByRole('dialog', { name: '封面' })
    expect(await within(sheet).findByRole('link', { name: '星原摄影社' })).toHaveAttribute(
      'href',
      'https://example.org/xingyuan',
    )
    expect(within(sheet).getByText('主图')).toBeInTheDocument()

    await user.click(await within(sheet).findByRole('button', { name: '把第 2 张设为主图' }))
    expect(await screen.findByText('主图已换好')).toBeInTheDocument()
    await waitFor(() => expect(db.books[0]?.cover_photo_id).toBe(ids[1]))

    await user.click(await within(sheet).findByRole('button', { name: '删掉第 1 张配图' }))
    await waitFor(() =>
      expect(within(sheet).queryByRole('button', { name: '删掉第 2 张配图' })).not.toBeInTheDocument(),
    )
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await within(sheet).findByRole('button', { name: '删掉第 2 张配图' })).toBeInTheDocument()
    expect(within(sheet).getByRole('button', { name: '再加一张封面图' })).toBeInTheDocument()

    await user.click(within(sheet).getByRole('button', { name: '关闭面板' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('in an archived book offers only where the cover comes from', async () => {
    seedCover(1)
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = renderApp(path)
    await user.click(await screen.findByRole('button', { name: '封面来源' }))
    const sheet = await screen.findByRole('dialog', { name: '封面' })
    expect(await within(sheet).findByRole('link', { name: '星原摄影社' })).toBeInTheDocument()
    expect(within(sheet).queryByRole('button', { name: /删掉|设为主图|再加/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '邀请' })).not.toBeInTheDocument()
  })
})

describe('今天 without a cover', () => {
  it('keeps the plain header and a single 加封面 link, with no empty band', async () => {
    renderApp(path)
    expect(await screen.findByRole('button', { name: '加封面' })).toBeInTheDocument()
    expect(screen.queryByTestId('today-hero')).not.toBeInTheDocument()
    expect(screen.getByRole('banner')).not.toHaveClass('tp-on-image')
    expect(screen.queryByRole('button', { name: '换封面' })).not.toBeInTheDocument()
  })
})

describe('TodaySkeleton', () => {
  const book = (cover: string | null): Book => ({ ...(db.books[0] as Book), cover_photo_id: cover })

  it('reserves the cover box when the overview says there is a cover', () => {
    render(<TodaySkeleton book={book('00000000-0000-4000-8000-0000000c0000')} />)
    expect(screen.getByTestId('today-hero')).toBeInTheDocument()
  })

  it('draws the plain header when there is no cover, or the book is not known yet', () => {
    const { unmount } = render(<TodaySkeleton book={book(null)} />)
    expect(screen.queryByTestId('today-hero')).not.toBeInTheDocument()
    unmount()
    render(<TodaySkeleton />)
    expect(screen.queryByTestId('today-hero')).not.toBeInTheDocument()
    expect(screen.getByText('正在加载')).toBeInTheDocument()
  })
})
