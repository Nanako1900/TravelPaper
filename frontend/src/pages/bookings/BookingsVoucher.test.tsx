import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { routes } from '@/app/paths'
import { pngFile, useFetchUploads } from '@/features/attachments/testUtils'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { renderApp } from '@/test/render'

describe('预订清单: 传凭证 on each row', () => {
  useFetchUploads()

  it('shows how many vouchers a booking has, and opens them from the row', async () => {
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    const button = await screen.findByRole('button', { name: '「河畔旅舍 2 晚」的凭证' })
    expect(button).toHaveTextContent('凭证 · 1')
    await user.click(button)
    const sheet = await screen.findByRole('dialog', { name: '河畔旅舍 2 晚 · 凭证' })
    expect(await within(sheet).findByRole('button', { name: '看 河畔旅舍订单.png' })).toBeInTheDocument()
  })

  it('uploads a voucher straight from a row that has none', async () => {
    const { user } = renderApp(routes.bookings(SAMPLE.bookId))
    const button = await screen.findByRole('button', { name: '「办电话卡」的凭证' })
    expect(button).toHaveTextContent('传凭证')
    await user.click(button)
    const sheet = await screen.findByRole('dialog', { name: '办电话卡 · 凭证' })
    await user.upload(within(sheet).getByLabelText('选文件'), pngFile('电话卡收据.png'))
    expect(await within(sheet).findByRole('button', { name: '看 电话卡收据.png' })).toBeInTheDocument()
    expect(db.attachments.find((a) => a.filename === '电话卡收据.png')).toMatchObject({
      role: 'voucher',
      target: { type: 'booking', id: SAMPLE.bookings.sim },
    })
  })
})
