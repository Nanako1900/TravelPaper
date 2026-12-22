import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Attachment } from '@/api/types'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { formatDayLabel } from '@/lib/time'
import { db, dayKey, daySummary } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { dbItem, editedByOther, tripDay } from '@/test/sampleData'

type User = ReturnType<typeof renderApp>['user']

const dayAlt = () => `${formatDayLabel(tripDay(0))}的配图`

/** Put more 配图 on the first day, newer than the sample one. */
function seedDayPhotos(n: number): string[] {
  const first = db.attachments.find((a) => a.id === A.day1Photo) as Attachment
  return Array.from({ length: n }, (_, i) => {
    const id = `00000000-0000-4000-8000-00000000f0${String(i).padStart(2, '0')}`
    const at = new Date(Date.parse(first.created_at) + (i + 1) * 60_000).toISOString()
    db.attachments.push({ ...first, id, created_at: at, updated_at: at, filename: `p${i}.png` })
    db.files.set(id, db.files.get(A.day1Photo) as never)
    return id
  })
}

/** The controls of a day's pictures open under 配图. */
async function openControls(user: User) {
  const toggle = await screen.findByRole('button', { name: '配图' })
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await user.click(toggle)
}

async function addPhoto(user: User, button: string, fill?: (sheet: HTMLElement) => Promise<void>) {
  await user.click(screen.getByRole('button', { name: button }))
  const sheet = await screen.findByRole('dialog')
  await user.upload(within(sheet).getByLabelText('图片'), pngFile('新图.png'))
  await fill?.(sheet)
  await user.click(within(sheet).getByRole('button', { name: '保存' }))
  return sheet
}

describe('配图', () => {
  useFetchUploads()

  it('shows a day’s photo from a website with its source, which opens the source', async () => {
    renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const img = await screen.findByRole('img', { name: dayAlt() })
    const figure = img.closest('figure') as HTMLElement
    expect(within(figure).getByText(/来源：/)).toBeInTheDocument()
    expect(within(figure).getByRole('link', { name: '雾川观光协会' })).toHaveAttribute(
      'href',
      'https://example.org/wuchuan',
    )
    expect(within(figure).queryByText(/作者|许可/)).not.toBeInTheDocument()
  })

  it('shows a day’s only picture once, with nothing to change until 配图 is opened', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await screen.findByRole('img', { name: dayAlt() })
    expect(screen.queryByRole('list', { name: /全部配图/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /删掉第|再加一张配图/ })).not.toBeInTheDocument()

    await openControls(user)
    expect(screen.getByRole('button', { name: '删掉第 1 张配图' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '再加一张配图' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '配图' }))
    expect(screen.queryByRole('button', { name: '删掉第 1 张配图' })).not.toBeInTheDocument()
  })

  it('shows another of several pictures large, without making it the main one', async () => {
    const [second] = seedDayPhotos(1)
    const photo = db.attachments.find((a) => a.id === second) as Attachment
    photo.photo = { origin: 'external', source_name: '星原旅游网', source_url: 'https://example.org/second' }
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const strip = await screen.findByRole('list', { name: '全部配图，共 2 张' })
    const small = within(strip).getAllByRole('button')
    expect(small.map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false'])
    await user.click(small[1] as HTMLElement)
    expect(await screen.findByRole('link', { name: '星原旅游网' })).toBeInTheDocument()
    expect(small.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true'])
    expect(daySummary(SAMPLE.bookId, tripDay(0)).photo_id).toBe(A.day1Photo)
  })

  it('writes nothing under our own picture, and says an AI picture is AI-made', async () => {
    const photo = db.attachments.find((a) => a.id === A.day1Photo) as Attachment
    photo.photo = { origin: 'own', source_name: '小禾', source_url: null }
    const { unmount } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const own = (await screen.findByRole('img', { name: dayAlt() })).closest('figure') as HTMLElement
    expect(own.querySelector('figcaption')).toBeNull()
    expect(within(own).queryByText(/小禾/)).not.toBeInTheDocument()
    unmount()

    photo.photo = { origin: 'ai_generated', source_name: '示例绘图', source_url: 'https://example.org/ai' }
    renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    const ai = (await screen.findByRole('img', { name: dayAlt() })).closest('figure') as HTMLElement
    expect(within(ai).getByText('AI 生成')).toBeInTheDocument()
    expect(within(ai).getByRole('link', { name: '示例绘图' })).toHaveAttribute('href', 'https://example.org/ai')
  })

  it('adds another picture without replacing the main one; a web picture needs its https address', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await openControls(user)
    const sheet = await addPhoto(user, '再加一张配图', async (s) => {
      expect(within(s).queryByLabelText('来源网址')).not.toBeInTheDocument()
      await user.click(within(s).getByRole('radio', { name: '网上的照片' }))
      expect(within(s).getByLabelText('来源名字')).toHaveValue('')
    })
    expect(await within(sheet).findByText('写上来源，没有来源不能保存')).toBeInTheDocument()
    expect(within(sheet).getByText('这类图要写来源网址')).toBeInTheDocument()
    expect(within(sheet).queryByLabelText('作者')).not.toBeInTheDocument()
    expect(within(sheet).queryByLabelText('许可')).not.toBeInTheDocument()

    await user.type(within(sheet).getByLabelText('来源名字'), '星原旅游网')
    await user.type(within(sheet).getByLabelText('来源网址'), 'http://example.org/day1')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('网址要以 https:// 开头')).toBeInTheDocument()
    await user.clear(within(sheet).getByLabelText('来源网址'))
    await user.type(within(sheet).getByLabelText('来源网址'), 'https://example.org/day1')
    await user.click(within(sheet).getByRole('button', { name: '保存' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('配图已加上')).toBeInTheDocument()
    const list = await screen.findByRole('list', { name: '全部配图，共 2 张' })
    expect(within(list).getByText('主图')).toBeInTheDocument()
    const day = daySummary(SAMPLE.bookId, tripDay(0))
    expect(day.photo_id).toBe(A.day1Photo)
    expect(day.photo_ids).toHaveLength(2)
    expect(db.trash.some((t) => t.value.id === A.day1Photo)).toBe(false)

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(daySummary(SAMPLE.bookId, tripDay(0)).photo_ids).toEqual([A.day1Photo]))
  })

  it('picks another picture as the main one through the day, and 撤回 puts it back', async () => {
    const [second] = seedDayPhotos(1)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await openControls(user)
    await screen.findByRole('list', { name: '全部配图，共 2 张' })
    await user.click(screen.getByRole('button', { name: '把第 2 张设为主图' }))
    expect(await screen.findByText('主图已换好')).toBeInTheDocument()
    expect(db.dayMeta.get(dayKey(SAMPLE.bookId, tripDay(0)))?.photo_id).toBe(second)
    expect(await screen.findByRole('button', { name: '把第 1 张设为主图' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(daySummary(SAMPLE.bookId, tripDay(0)).photo_id).toBe(A.day1Photo))
  })

  it('deletes one picture; the earliest left becomes the main one', async () => {
    seedDayPhotos(1)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await openControls(user)
    await screen.findByRole('list', { name: '全部配图，共 2 张' })
    await user.click(screen.getByRole('button', { name: '删掉第 1 张配图' }))
    expect(await screen.findByText('配图已删掉')).toBeInTheDocument()
    await waitFor(() => expect(daySummary(SAMPLE.bookId, tripDay(0)).photo_ids).toHaveLength(1))
    expect(db.trash.some((t) => t.value.id === A.day1Photo)).toBe(true)
  })

  it('stops at 6 pictures', async () => {
    seedDayPhotos(5)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await openControls(user)
    await screen.findByRole('list', { name: '全部配图，共 6 张' })
    expect(screen.getByText('最多放 6 张，删掉一张才能再加。')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '再加一张配图' })).not.toBeInTheDocument()
  })

  it('refuses an AI picture as a stay’s photo', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /入住河畔旅舍/ }))
    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const editor = await screen.findByRole('dialog', { name: '改这一条' })
    await user.click(within(editor).getByRole('button', { name: '再加一张配图' }))
    const sheet = await screen.findByRole('dialog', { name: '加配图' })
    await user.upload(within(sheet).getByLabelText('图片'), pngFile('新图.png'))
    await user.click(within(sheet).getByRole('radio', { name: 'AI 生成' }))
    await user.click(within(sheet).getByRole('button', { name: '保存' }))
    expect(await within(sheet).findByText('AI 生成的图不能当作住处或景点的实景照片。')).toBeInTheDocument()
  })

  it('adds item photos; choosing the main one on a changed item says who changed it and can keep mine', async () => {
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await user.click(await screen.findByRole('button', { name: /入住河畔旅舍/ }))
    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const editor = await screen.findByRole('dialog', { name: '改这一条' })
    // The 示例之旅's inn already has two pictures (the item detail's).
    await user.click(within(editor).getByRole('button', { name: '再加一张配图' }))
    await user.upload(
      within(await screen.findByRole('dialog', { name: '加配图' })).getByLabelText('图片'),
      pngFile('a.png'),
    )
    await user.click(within(screen.getByRole('dialog', { name: '加配图' })).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(dbItem('入住河畔旅舍').photo_ids).toHaveLength(3))
    expect(dbItem('入住河畔旅舍').cover_photo_id).toBe(dbItem('入住河畔旅舍').photo_ids?.[0])

    const editor2 = screen.getByRole('dialog', { name: '改这一条' })
    await user.click(await within(editor2).findByRole('button', { name: '再加一张配图' }))
    await user.upload(
      within(await screen.findByRole('dialog', { name: '加配图' })).getByLabelText('图片'),
      pngFile('b.png'),
    )
    await user.click(within(screen.getByRole('dialog', { name: '加配图' })).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(dbItem('入住河畔旅舍').photo_ids).toHaveLength(4))

    const block = screen.getByRole('dialog', { name: '改这一条' })
    editedByOther('入住河畔旅舍', { note: '前台 22 点关门' })
    await user.click(await within(block).findByRole('button', { name: '把第 2 张设为主图' }))
    const alert = await within(block).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(dbItem('入住河畔旅舍').cover_photo_id).toBe(dbItem('入住河畔旅舍').photo_ids?.[1]))
    expect(dbItem('入住河畔旅舍').note).toBe('前台 22 点关门')
  })

  it('adds and removes the book cover on 今天, crediting my own picture to me', async () => {
    const { user } = renderApp(routes.today(SAMPLE.bookId))
    await screen.findByRole('button', { name: '加封面' })
    const sheet = await addPhoto(user, '加封面', async (s) => {
      // Our own picture asks for nothing but the file.
      expect(within(s).queryByLabelText('来源名字')).not.toBeInTheDocument()
      expect(within(s).queryByLabelText('来源网址')).not.toBeInTheDocument()
    })
    await waitFor(() => expect(sheet).not.toBeInTheDocument())
    // The cover becomes the header's background; its credit and controls sit behind 换封面.
    await screen.findByRole('img', { name: '示例之旅的封面' })
    await user.click(screen.getByRole('button', { name: '换封面' }))
    const manage = await screen.findByRole('dialog', { name: '封面' })
    const img = await within(manage).findByRole('img', { name: '示例之旅的封面' })
    const figure = img.closest('figure') as HTMLElement
    expect(figure.querySelector('figcaption')).toBeNull()
    const cover = db.attachments.find((a) => a.target?.type === 'book')
    expect(cover?.photo).toEqual({ origin: 'own', source_name: '阿树', source_url: null })

    await user.click(screen.getByRole('button', { name: '删掉第 1 张配图' }))
    await waitFor(() => expect(screen.queryByRole('img', { name: '示例之旅的封面' })).not.toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('img', { name: '示例之旅的封面' })).toBeInTheDocument()
  })

  it('shows no photo controls in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(routes.day(SAMPLE.bookId, tripDay(0)))
    await screen.findByRole('img', { name: dayAlt() })
    expect(screen.queryByRole('button', { name: /配图|封面/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /设为主图/ })).not.toBeInTheDocument()
  })
})
