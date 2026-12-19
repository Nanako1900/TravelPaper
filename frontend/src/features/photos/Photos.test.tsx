import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { formatDayLabel } from '@/lib/time'
import { db, daySummary } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { dbItem, editedByOther, tripDay } from '@/test/sampleData'

type User = ReturnType<typeof renderApp>['user']

async function fillSheet(user: User, sheet: HTMLElement, file = pngFile('新图.png')) {
  await user.upload(within(sheet).getByLabelText('图片'), file)
}

describe('配图', () => {
  useFetchUploads()

  it('shows a day’s photo in the day header with its credit', async () => {
    renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const img = await screen.findByRole('img', { name: `${formatDayLabel(tripDay(0))}的配图` })
    const figure = img.closest('figure') as HTMLElement
    expect(within(figure).getByText('网上的照片')).toBeInTheDocument()
    expect(within(figure).getByRole('link', { name: '来源：雾川观光协会' })).toHaveAttribute(
      'href',
      'https://example.org/wuchuan',
    )
  })

  it('replaces a day’s photo only with a source, and 撤回 brings the old one back', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await screen.findByRole('img', { name: /的配图$/ })
    await user.click(screen.getByRole('button', { name: '换配图' }))
    const sheet = await screen.findByRole('dialog', { name: '换配图' })
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('选一张图片')).toBeInTheDocument()

    await fillSheet(user, sheet)
    await user.clear(within(sheet).getByLabelText('来源名字'))
    await user.click(within(sheet).getByRole('radio', { name: '网上的照片' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('写上来源，没有来源不能保存')).toBeInTheDocument()
    expect(within(sheet).getByText('网上的照片要写来源网址')).toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('来源名字'), '星原旅游网')
    await user.type(within(sheet).getByLabelText('来源网址'), 'https://example.org/day1')
    await user.type(within(sheet).getByLabelText('许可'), 'CC BY 4.0')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('配图已加上')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: '来源：星原旅游网' })).toBeInTheDocument()
    expect(screen.getByText('许可：CC BY 4.0')).toBeInTheDocument()
    const now = daySummary(SAMPLE.bookId, tripDay(0)).photo_id
    expect(now).not.toBe(A.day1Photo)
    expect(db.trash.some((t) => t.value.id === A.day1Photo)).toBe(true)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('link', { name: '来源：雾川观光协会' })).toBeInTheDocument()
    expect(daySummary(SAMPLE.bookId, tripDay(0)).photo_id).toBe(A.day1Photo)
  })

  it('refuses an AI picture as a stay’s photo', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /入住河畔旅舍/ }))
    const editor = await screen.findByRole('dialog', { name: '改这一条' })
    await user.click(within(editor).getByRole('button', { name: '加配图' }))
    const sheet = await screen.findByRole('dialog', { name: '加配图' })
    await fillSheet(user, sheet)
    await user.click(within(sheet).getByRole('radio', { name: 'AI 生成' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('AI 生成的图不能当作住处或景点的实景照片。')).toBeInTheDocument()
  })

  it('adds an item photo; on a version conflict says who changed it and can keep mine', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /入住河畔旅舍/ }))
    const editor = await screen.findByRole('dialog', { name: '改这一条' })
    editedByOther('入住河畔旅舍', { note: '前台 22 点关门' })
    await user.click(within(editor).getByRole('button', { name: '加配图' }))
    const sheet = await screen.findByRole('dialog', { name: '加配图' })
    await fillSheet(user, sheet)
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(dbItem('入住河畔旅舍').cover_photo_id).not.toBeNull())
    expect(dbItem('入住河畔旅舍').note).toBe('前台 22 点关门')
    expect(await screen.findByText('配图已加上')).toBeInTheDocument()
  })

  it('adds and removes the book cover on 今天, crediting my own picture to me', async () => {
    const { user } = renderApp(routes.today(SAMPLE.bookId))
    await user.click(await screen.findByRole('button', { name: '加封面' }))
    const sheet = await screen.findByRole('dialog', { name: '封面' })
    await fillSheet(user, sheet)
    expect(within(sheet).getByLabelText('来源名字')).toHaveValue('阿树拍的')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    const img = await screen.findByRole('img', { name: '示例之旅的封面' })
    const figure = img.closest('figure') as HTMLElement
    expect(within(figure).getByText('自己拍的')).toBeInTheDocument()
    expect(within(figure).getByText('来源：阿树拍的')).toBeInTheDocument()
    expect(db.books[0]?.cover_photo_id).not.toBeNull()

    await user.click(screen.getByRole('button', { name: '删封面' }))
    await waitFor(() => expect(screen.queryByRole('img', { name: '示例之旅的封面' })).not.toBeInTheDocument())
    expect(db.books[0]?.cover_photo_id).toBeNull()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('img', { name: '示例之旅的封面' })).toBeInTheDocument()
  })

  it('shows no photo controls in an archived book without a photo', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(routes.today(SAMPLE.bookId))
    await screen.findByText('示例之旅')
    expect(screen.queryByRole('button', { name: '加封面' })).not.toBeInTheDocument()
  })
})
