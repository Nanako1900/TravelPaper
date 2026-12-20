import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_ATTACHMENTS as A } from '@/mocks/fixtures/sampleAttachments'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'
import { tripDay } from '@/test/sampleData'
import { pngFile, storedAttachment, touchAttachment, useFetchUploads } from './testUtils'

describe('Attachments on content', () => {
  useFetchUploads()

  it('on a booking: shows the voucher, adds one, removes one with 撤回', async () => {
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await user.click(await screen.findByRole('button', { name: '改「河畔旅舍 2 晚」' }))
    const sheet = await screen.findByRole('dialog', { name: '改预订项' })
    const block = within(sheet).getByRole('region', { name: '附件' })
    expect(await within(block).findByRole('button', { name: '看 河畔旅舍订单.png' })).toBeInTheDocument()
    expect(within(block).getByText(/同行人都能看到/)).toBeInTheDocument()

    await user.upload(within(block).getByLabelText('选文件'), pngFile('入住确认.png'))
    expect(await within(block).findByRole('button', { name: '看 入住确认.png' })).toBeInTheDocument()
    const added = db.attachments.find((a) => a.filename === '入住确认.png')
    expect(added).toMatchObject({ role: 'voucher', target: { type: 'booking', id: SAMPLE.bookings.hotelA } })

    await user.click(within(block).getByRole('button', { name: '删掉 河畔旅舍订单.png' }))
    await waitFor(() =>
      expect(within(block).queryByRole('button', { name: '看 河畔旅舍订单.png' })).not.toBeInTheDocument(),
    )
    await user.click(screen.getByRole('button', { name: '撤回' }))
    expect(await within(block).findByRole('button', { name: '看 河畔旅舍订单.png' })).toBeInTheDocument()
  })

  it('on a personal expense says the receipt is mine alone', async () => {
    const { user } = renderApp(routes.ledger(SAMPLE.bookId))
    await user.click(await screen.findByRole('button', { name: '看「雾川百货的外套」' }))
    const sheet = await screen.findByRole('dialog')
    const block = within(sheet).getByRole('region', { name: '小票' })
    expect(await within(block).findByRole('button', { name: '看 百货小票.png' })).toBeInTheDocument()
    expect(within(block).getByText(/小票也只有你能看到/)).toBeInTheDocument()
    expect(storedAttachment(A.coatReceipt)?.visibility).toBe('private')
  })

  it('on an item: a PDF opens in a new tab, through the authenticated endpoint', async () => {
    const tab = { location: { href: '' }, close: vi.fn() }
    const open = vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window)
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(2)))
    await user.click(await screen.findByRole('button', { name: /雾川 → 星原 特急/ }))
    // The item's detail lists it among its vouchers.
    const vouchers = await screen.findByRole('region', { name: '凭证' })
    await user.click(await within(vouchers).findByRole('button', { name: '打开 特急车票.pdf' }))
    expect(open).toHaveBeenCalledWith('', '_blank')
    await waitFor(() => expect(tab.location.href).toMatch(/^blob:/))
  })

  it('on a removal conflict says who changed it and can keep theirs', async () => {
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    await user.click(await screen.findByRole('button', { name: '改「河畔旅舍 2 晚」' }))
    const sheet = await screen.findByRole('dialog', { name: '改预订项' })
    const block = within(sheet).getByRole('region', { name: '附件' })
    await within(block).findByRole('button', { name: '看 河畔旅舍订单.png' })
    touchAttachment(A.hotelVoucher, SAMPLE.members.he)
    await user.click(within(block).getByRole('button', { name: '删掉 河畔旅舍订单.png' }))
    const alert = await within(block).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    await user.click(within(alert).getByRole('button', { name: '用对方的' }))
    await waitFor(() => expect(within(block).queryByRole('alert')).not.toBeInTheDocument())
    expect(storedAttachment(A.hotelVoucher)).toBeDefined()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    const { user } = renderApp(routes.day(SAMPLE.bookId, tripDay(2)))
    await user.click(await screen.findByRole('button', { name: /雾川 → 星原 特急/ }))
    const vouchers = await screen.findByRole('region', { name: '凭证' })
    expect(await within(vouchers).findByRole('button', { name: '打开 特急车票.pdf' })).toBeInTheDocument()
    expect(screen.queryByLabelText('选文件')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^删掉/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '编辑' })).not.toBeInTheDocument()
  })
})
