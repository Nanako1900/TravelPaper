import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { useAlbumTestUploads, jpegFile } from '@/features/album/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { server } from '@/mocks/server'
import { renderApp, waitForPage } from '@/test/render'
import { dbItem, tripDay } from '@/test/sampleData'

const B = SAMPLE.bookId

async function openAlbum(path = routes.album(B)) {
  const r = renderApp(path)
  await screen.findByRole('heading', { level: 1, name: '图册' })
  await waitFor(() => expect(screen.getAllByRole('button', { name: /^看大图/ }).length).toBeGreaterThan(0))
  return r
}

describe('图册: the wall', () => {
  it('groups by day, 未归类 last, with placeholders for a RAW and a preview on its way', async () => {
    await openAlbum()
    expect(screen.getByRole('region', { name: /^第1天 ·/ })).toBeInTheDocument()
    const days = screen
      .getAllByRole('heading', { level: 2 })
      .map((h) => h.textContent ?? '')
      .filter((t) => /^(第|未归类)/.test(t))
    expect(days).toHaveLength(5)
    expect(days.at(-1)).toMatch(/^未归类/)
    const raw = screen.getByRole('button', { name: '看大图：DSC_0420.DNG' })
    expect(within(raw).getByText('DNG')).toBeInTheDocument()
    expect(within(raw).getByText('没有预览')).toBeInTheDocument()
    expect(
      within(screen.getByRole('button', { name: '看大图：IMG_1033.HEIC' })).getByText('预览生成中'),
    ).toBeInTheDocument()
    // My deleted photo is not on the wall, it waits under 我删掉的.
    expect(screen.queryByRole('button', { name: '看大图：IMG_2015.HEIC' })).not.toBeInTheDocument()
    expect(screen.getByText(/我删掉的/)).toBeInTheDocument()
  })

  it('switches to 按景点: each day split by the itinerary’s items, in their order', async () => {
    const { user } = await openAlbum()
    await user.click(screen.getByRole('button', { name: '按景点' }))
    expect(screen.getByRole('button', { name: '按景点' })).toHaveAttribute('aria-pressed', 'true')
    const day1 = screen.getByRole('region', { name: /^第1天 ·/ })
    const places = within(day1)
      .getAllByRole('heading', { level: 3 })
      .map((h) => h.firstChild?.textContent)
    expect(places).toEqual(['到雾川站', '入住河畔旅舍', '老街散步'])
    const day2 = screen.getByRole('region', { name: /^第2天 ·/ })
    expect(within(day2).getAllByRole('heading', { level: 3 }).at(-1)).toHaveTextContent('没归到景点')
  })

  it('shows one 景点 from its item, with 返回 to the item and uploads going there', async () => {
    const item = dbItem('老街散步')
    await openAlbum(routes.album(B, { date: item.date, item: item.id }))
    expect(screen.getAllByRole('button', { name: /^看大图/ })).toHaveLength(3)
    expect(screen.getByRole('link', { name: /返回/ })).toHaveAttribute('href', routes.item(B, item.date, item.id))
    expect(screen.getByRole('region', { name: '传照片' })).toHaveTextContent(/传到.*第1天.*老街散步/)
  })

  it('says so when there are no photos', async () => {
    db.albumPhotos = []
    renderApp(routes.album(B))
    expect(await screen.findByText(/还没有照片/)).toBeInTheDocument()
  })
})

describe('图册: the viewer', () => {
  it('opens a photo with who took it, when and where, the original to download, and goes to the next', async () => {
    const { user } = await openAlbum()
    await user.click(screen.getByRole('button', { name: '看大图：IMG_1001.HEIC' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('小禾 拍的')
    expect(dialog).toHaveTextContent(/拍摄于 .*14:41/)
    expect(dialog).toHaveTextContent(/归在 第1天 .* · 到雾川站/)
    const download = within(dialog).getByRole('link', { name: '下载原图' })
    expect(download.getAttribute('href')).toMatch(/\/album\/photos\/[^/]+\/original$/)
    expect(download).toHaveAttribute('download', 'IMG_1001.HEIC')
    // Someone else's photo: no 删除.
    expect(within(dialog).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: '下一张' }))
    await waitFor(() => expect(screen.getByRole('dialog')).toHaveTextContent('阿树 拍的'))
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })
})

describe('图册: choosing several', () => {
  it('deletes my photos with 撤回, and will not delete someone else’s', async () => {
    const { user } = await openAlbum()
    await user.click(screen.getByRole('button', { name: '选择' }))
    await user.click(screen.getByRole('button', { name: '选中 IMG_1001.HEIC' }))
    const bar = screen.getByRole('region', { name: '已选 1 张' })
    expect(within(bar).getByRole('button', { name: '删除' })).toBeDisabled()
    expect(bar).toHaveTextContent('只能删除自己传的照片')
    await user.click(screen.getByRole('button', { name: '选中 IMG_1001.HEIC' }))
    await user.click(screen.getByRole('button', { name: '选中 IMG_2001.HEIC' }))
    await user.click(screen.getByRole('button', { name: '选中 IMG_2002.HEIC' }))
    await user.click(within(screen.getByRole('region', { name: '已选 2 张' })).getByRole('button', { name: '删除' }))
    expect(await screen.findByText('已删除 2 张')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('button', { name: /IMG_2001/ })).not.toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: /撤回/ }))
    expect(await screen.findByText('已恢复 2 张')).toBeInTheDocument()
    await screen.findByRole('button', { name: /IMG_2001/ })
  })

  it('moves photos to another day (anyone may)', async () => {
    const { user } = await openAlbum()
    await user.click(screen.getByRole('button', { name: '选择' }))
    await user.click(screen.getByRole('button', { name: '选中 IMG_1001.HEIC' }))
    await user.click(screen.getByRole('button', { name: '改归属' }))
    const sheet = await screen.findByRole('dialog', { name: '把 1 张移到' })
    await user.click(within(sheet).getByRole('radio', { name: '未归类' }))
    await user.click(within(sheet).getByRole('button', { name: '移过去' }))
    expect(await screen.findByText('已移动 1 张')).toBeInTheDocument()
    const moved = db.albumPhotos.find((p) => p.filename === 'IMG_1001.HEIC')!
    expect([moved.date, moved.item_id]).toEqual([null, null])
  })

  it('downloads the chosen ones as one ZIP through a ticket', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const { user } = await openAlbum()
    await user.click(screen.getByRole('button', { name: '选择' }))
    await user.click(screen.getByRole('button', { name: '选中 IMG_1001.HEIC' }))
    await user.click(screen.getByRole('button', { name: '下载' }))
    await waitFor(() => expect(click).toHaveBeenCalled())
    const a = click.mock.contexts[0] as HTMLAnchorElement
    expect(a.href).toMatch(/\/album\/download\?selection=[A-Za-z0-9_-]{43}$/)
    expect(db.albumTickets.size).toBe(1)
  })
})

describe('图册: download', () => {
  afterEach(() => vi.restoreAllMocks())

  it('downloads the whole book, and says so in words when a ZIP is already on its way', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const { user } = await openAlbum(routes.album(B, { date: tripDay(1) }))
    await user.click(screen.getByRole('button', { name: '下载这一天' }))
    await waitFor(() => expect(click).toHaveBeenCalledTimes(1))
    expect((click.mock.contexts[0] as HTMLAnchorElement).href).toContain(`/album/download?date=${tripDay(1)}`)
    server.use(http.head('*/api/v1/books/:id/album/download', () => new HttpResponse(null, { status: 409 })))
    await user.click(screen.getByRole('button', { name: '整本下载' }))
    expect(await screen.findByText('已经有一个压缩包在下载，等它下完再试。')).toBeInTheDocument()
    expect(click).toHaveBeenCalledTimes(1)
  })
})

describe('图册: uploading', () => {
  useAlbumTestUploads()

  it('uploads a photo where it was opened from: register, original, complete — and it joins the wall', async () => {
    const item = dbItem('雾川博物馆')
    const { user } = await openAlbum(routes.album(B, { date: item.date, item: item.id }))
    await user.upload(screen.getByLabelText('从相册选'), jpegFile('IMG_3001.JPG'))
    expect(await screen.findByText('已传好')).toBeInTheDocument()
    const stored = db.albumPhotos.find((p) => p.filename === 'IMG_3001.JPG')!
    expect(stored).toMatchObject({ state: 'ready', item_id: item.id, date: item.date, mime: 'image/jpeg' })
    expect(db.albumFiles.get(stored.id)?.original).toEqual(new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 1, 2, 3, 4]))
    await screen.findByRole('button', { name: '看大图：IMG_3001.JPG' })
  })

  it('skips a photo already there, refuses a video, and keeps going with the rest', async () => {
    const { user } = await openAlbum()
    await user.upload(screen.getByLabelText('从相册选'), jpegFile('a.jpg', 7))
    await screen.findByText('已传好')
    await user.upload(screen.getByLabelText('从相册选'), [
      jpegFile('a-again.jpg', 7),
      // A picker filters by type; the name still gives a video away.
      new File([new Uint8Array(4)], 'clip.mov', { type: 'image/jpeg' }),
    ])
    expect(await screen.findByText('图册里已经有这张，跳过了')).toBeInTheDocument()
    expect(screen.getByText(/图册暂时不收视频/)).toBeInTheDocument()
    expect(db.albumPhotos.filter((p) => p.filename.startsWith('a'))).toHaveLength(1)
  })

  it('stops with the limits when the album is full, and 重试 works once there is room', async () => {
    server.use(
      http.post('*/api/v1/books/:id/album/photos', () =>
        HttpResponse.json(
          { error: { code: 'album_full', message: 'album full', details: { used_bytes: 19.9e9, limit_bytes: 20e9 } } },
          { status: 409 },
        ),
      ),
    )
    const { user } = await openAlbum()
    await user.upload(screen.getByLabelText('从相册选'), jpegFile('b.jpg'))
    expect(await screen.findByText(/图册满了（已用 19.9 GB，上限 20 GB）/)).toBeInTheDocument()
    server.resetHandlers()
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('已传好')).toBeInTheDocument()
  })

  it('lists my unfinished registration from last time, and 放弃 frees it', async () => {
    const { user } = await openAlbum()
    const left = await screen.findByRole('region', { name: '上次没传完' })
    expect(left).toHaveTextContent('IMG_2050.HEIC')
    await user.click(within(left).getByRole('button', { name: '放弃' }))
    await waitFor(() => expect(screen.queryByRole('region', { name: '上次没传完' })).not.toBeInTheDocument())
    expect(db.albumPhotos.some((p) => p.filename === 'IMG_2050.HEIC')).toBe(false)
  })

  it('remembers the queue across a reload (names, not bytes) and asks to pick the file again', async () => {
    window.localStorage.setItem(
      'tp:album-uploads',
      JSON.stringify([
        { key: 'k1', bookId: B, owner: SAMPLE.members.me, name: 'IMG_9.HEIC', size: 5, destination: {} },
      ]),
    )
    await openAlbum()
    await waitForPage()
    expect(screen.getByText(/上次没传完 · 重新选这张照片就会接着传/)).toBeInTheDocument()
  })
})

describe('图册: entries in the itinerary and the 旅书', () => {
  it('shows 这一天的照片 on a day and 这里的照片 on an item, leading to the filtered album', async () => {
    const item = dbItem('老街散步')
    const day = renderApp(routes.day(B, item.date))
    const link = await screen.findByRole('link', { name: '这一天的照片 6 张' })
    expect(link).toHaveAttribute('href', routes.album(B, { date: item.date }))
    day.unmount()
    renderApp(routes.item(B, item.date, item.id))
    const here = await screen.findByRole('link', { name: '这里的照片 3 张' })
    expect(here).toHaveAttribute('href', routes.album(B, { date: item.date, item: item.id }))
    expect(screen.getAllByRole('link', { name: '传照片' })[0]).toHaveAttribute(
      'href',
      routes.album(B, { date: item.date, item: item.id, upload: true }),
    )
  })
})
