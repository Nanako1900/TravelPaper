import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, storedAttachment, touchAttachment, useFetchUploads } from '@/features/attachments/testUtils'
import { inboxOf, pageOf } from '@/mocks/attachments'
import { db } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { setScenario } from '@/mocks/scenario'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'

const path = routes.inbox(SAMPLE.bookId)

async function openInbox() {
  const app = renderApp(path)
  await screen.findByRole('heading', { level: 1, name: '待整理' })
  await waitForPage()
  return app
}

const grid = () => screen.getByRole('region', { name: /张$/ })
const tiles = () => within(grid()).getAllByRole('button')

describe('待整理', () => {
  useFetchUploads()

  it('shows a skeleton, then only my own pictures, newest first, with when they were added', async () => {
    renderApp(path)
    expect(screen.getAllByText('正在加载').length).toBeGreaterThan(0)
    await screen.findByRole('heading', { level: 1, name: '待整理' })
    await waitForPage()
    expect(screen.getByText('只有你能看到')).toBeInTheDocument()
    expect(grid()).toHaveAccessibleName('2 张')
    const names = tiles().map((b) => b.getAttribute('aria-label'))
    expect(names[0]).toMatch(/^IMG_0412\.png，加于 \d+\/\d+ \d\d:\d\d$/)
    expect(names[1]).toMatch(/^订单截图\.png，加于/)
    // 小禾's unfiled picture is his alone.
    expect(screen.queryByRole('button', { name: /IMG_7781/ })).not.toBeInTheDocument()
    expect(screen.getByText(/把待整理里的小票都记了/)).toBeInTheDocument()
    expect(screen.getByLabelText('拍一张')).toHaveAttribute('capture', 'environment')
    expect(screen.getByLabelText('选文件')).toHaveAttribute('multiple')
  })

  it('says what it is for when empty', async () => {
    db.attachments = db.attachments.filter((a) => a.role !== 'inbox')
    await openInbox()
    expect(screen.getByText(/这里放你拍的小票和订单截图/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '让 AI 填' })).toBeInTheDocument()
  })

  it('shows an error with 重试', async () => {
    server.use(http.get(api('/books/:bookId/inbox'), () => apiError('internal'), { once: true }))
    const { user } = renderApp(path)
    expect(await screen.findByRole('alert')).toHaveTextContent('服务器出了点问题')
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('region', { name: '2 张' })).toBeInTheDocument()
  })

  it('checks files before uploading, uploads the rest, and one 撤回 takes the batch back', async () => {
    const { user } = await openInbox()
    const doc = new File(['x'], '行程.docx', { type: 'application/msword' })
    const big = pngFile('大图.png', 21 * 1024 * 1024)
    // The picker's `accept` is only a hint (a phone may still offer anything): fire the change directly.
    fireEvent.change(screen.getByLabelText('选文件'), {
      target: { files: [doc, big, pngFile('小票1.png'), pngFile('小票2.png')] },
    })
    expect(screen.getByText('行程.docx 不是图片或 PDF，传不了。')).toBeInTheDocument()
    expect(screen.getByText('大图.png 超过 20 MB，传不了。')).toBeInTheDocument()
    expect(await screen.findByText('2 张放进待整理了')).toBeInTheDocument()
    expect(await screen.findByRole('region', { name: '4 张' })).toBeInTheDocument()
    expect(tiles()[0]).toHaveAccessibleName(/^小票2\.png/)
    const mine = db.attachments.filter((a) => a.filename.startsWith('小票'))
    expect(mine.map((a) => [a.role, a.uploaded_by_member_id])).toEqual([
      ['inbox', SAMPLE.members.me],
      ['inbox', SAMPLE.members.me],
    ])

    await user.click(screen.getByRole('button', { name: '不传 行程.docx 了' }))
    expect(screen.queryByText(/行程\.docx/)).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('region', { name: '2 张' })).toBeInTheDocument()
    expect(db.attachments.some((a) => a.filename.startsWith('小票'))).toBe(false)
  })

  it('keeps a failed upload with its reason and retries it', async () => {
    server.use(http.post(api('/books/:bookId/attachments'), () => apiError('internal'), { once: true }))
    const { user } = await openInbox()
    await user.upload(screen.getByLabelText('拍一张'), pngFile('车票.png'))
    expect(await screen.findByRole('alert')).toHaveTextContent('没传上去 · 服务器出了点问题')
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('region', { name: '3 张' })).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText(/没传上去/)).not.toBeInTheDocument())
  })

  it('files a picture onto a booking found by search, with 撤回', async () => {
    const { user } = await openInbox()
    await user.click(tiles()[1] as HTMLElement)
    const sheet = await screen.findByRole('dialog', { name: '这一张' })
    await user.click(within(sheet).getByRole('button', { name: '归到…' }))
    const picker = await screen.findByRole('dialog', { name: '归到哪里' })
    await user.click(within(picker).getByRole('radio', { name: '预订' }))
    await user.type(within(picker).getByLabelText('搜一下'), '星原山庄')
    await user.click(await within(picker).findByRole('button', { name: '归到 星原山庄 2 晚' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByText('已归好')).toBeInTheDocument()
    expect(await screen.findByRole('region', { name: '1 张' })).toBeInTheDocument()
    expect(storedAttachment(A.inboxScreenshot)).toMatchObject({
      role: 'voucher',
      target: { type: 'booking', id: SAMPLE.bookings.hotelB },
      version: 2,
    })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('region', { name: '2 张' })).toBeInTheDocument()
    expect(storedAttachment(A.inboxScreenshot)?.role).toBe('inbox')
  })

  it('files onto an itinerary item', async () => {
    const { user } = await openInbox()
    await user.click(tiles()[0] as HTMLElement)
    await user.click(await screen.findByRole('button', { name: '归到…' }))
    const picker = await screen.findByRole('dialog', { name: '归到哪里' })
    await user.click(within(picker).getByRole('radio', { name: '日程' }))
    await user.type(within(picker).getByLabelText('搜一下'), '博物馆')
    await user.click(await within(picker).findByRole('button', { name: '归到 雾川博物馆' }))
    await waitFor(() => expect(storedAttachment(A.inboxReceipt)?.target?.type).toBe('item'))
    // Next to the museum's own ticket (the item detail's sample voucher).
    expect(db.items.find((i) => i.title === '雾川博物馆')?.attachment_ids).toEqual([A.museumTicket, A.inboxReceipt])
  })

  it('records a new expense from a picture: the picture on top, filed onto it in the same change set', async () => {
    const { user } = await openInbox()
    await user.click(tiles()[0] as HTMLElement)
    await user.click(await screen.findByRole('button', { name: '记成一笔账' }))
    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(await within(sheet).findByRole('img', { name: 'IMG_0412.png' })).toBeInTheDocument()
    await user.type(within(sheet).getByLabelText('金额'), '1280')
    await user.type(within(sheet).getByLabelText(/说明/), '便利店')
    await user.click(within(sheet).getByRole('button', { name: '记下' }))

    expect(await screen.findByText('已记一笔，小票也挂上了')).toBeInTheDocument()
    const expense = db.expenses.find((e) => e.description === '便利店')
    expect(expense?.attachment_ids).toEqual([A.inboxReceipt])
    expect(storedAttachment(A.inboxReceipt)).toMatchObject({ role: 'receipt' })
    expect(await screen.findByRole('region', { name: '1 张' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('region', { name: '2 张' })).toBeInTheDocument()
    expect(db.expenses.some((e) => e.description === '便利店')).toBe(false)
  })

  it('deletes into the trash, undoably', async () => {
    const { user } = await openInbox()
    await user.click(tiles()[0] as HTMLElement)
    await user.click(await screen.findByRole('button', { name: '删掉' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(await screen.findByRole('region', { name: '1 张' })).toBeInTheDocument()
    expect(db.trash.some((t) => t.value.id === A.inboxReceipt)).toBe(true)
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await screen.findByRole('region', { name: '2 张' })).toBeInTheDocument()
  })

  it('on a version conflict says who changed it and can still delete', async () => {
    const { user } = await openInbox()
    touchAttachment(A.inboxReceipt, SAMPLE.members.me)
    await user.click(tiles()[0] as HTMLElement)
    const sheet = await screen.findByRole('dialog', { name: '这一张' })
    await user.click(within(sheet).getByRole('button', { name: '删掉' }))
    const alert = await within(sheet).findByRole('alert')
    expect(alert).toHaveTextContent('你刚改过这条')
    expect(alert).toHaveTextContent('现在：还在待整理')
    await user.click(within(alert).getByRole('button', { name: '删掉' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(storedAttachment(A.inboxReceipt)).toBeUndefined()
  })

  it('opens a picture large and zooms', async () => {
    const { user } = await openInbox()
    await user.click(tiles()[0] as HTMLElement)
    await user.click(await screen.findByRole('button', { name: '看大图' }))
    const viewer = await screen.findByRole('dialog', { name: '看大图' })
    expect(await within(viewer).findByRole('img', { name: 'IMG_0412.png' })).toHaveAttribute(
      'src',
      expect.stringMatching(/^blob:/),
    )
    await user.click(within(viewer).getByRole('button', { name: '放大' }))
    expect(within(viewer).getByText('2 倍')).toBeInTheDocument()
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '看大图' })).not.toBeInTheDocument())
    expect(screen.getByRole('dialog', { name: '这一张' })).toBeInTheDocument()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = await openInbox()
    expect(screen.queryByLabelText('选文件')).not.toBeInTheDocument()
    await user.click(tiles()[0] as HTMLElement)
    const sheet = await screen.findByRole('dialog', { name: '这一张' })
    expect(within(sheet).getByText('这本书已归档，只能看。')).toBeInTheDocument()
    expect(within(sheet).queryByRole('button', { name: '删掉' })).not.toBeInTheDocument()
  })

  it('a logged-out visitor goes back to the login entry', async () => {
    setScenario('logged-out')
    const { router } = renderApp(path)
    expect(await screen.findByRole('link', { name: '用 Nanako 登录' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
  })

  it('asks for 100 at a time and pages on with 再看更多', async () => {
    const asked: (string | null)[] = []
    server.use(
      http.get(api('/books/:bookId/inbox'), ({ request }) => {
        const q = new URL(request.url).searchParams
        asked.push(q.get('limit'))
        q.set('limit', '1')
        const book = db.books[0]
        const page = book ? pageOf(inboxOf(book), q) : null
        return HttpResponse.json(page && 'items' in page ? page : null)
      }),
    )
    const { user } = await openInbox()
    expect(grid()).toHaveAccessibleName('1 张')
    await user.click(screen.getByRole('button', { name: '再看更多' }))
    await waitFor(() => expect(grid()).toHaveAccessibleName('2 张'))
    expect(screen.queryByRole('button', { name: '再看更多' })).not.toBeInTheDocument()
    expect(asked).toEqual(['100', '100'])
  })
})
