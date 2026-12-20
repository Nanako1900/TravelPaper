import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Expense } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { http } from 'msw'

const path = routes.ledger(SAMPLE.bookId)
const list = () => screen.getByRole('region', { name: '明细' })
const rows = () => within(list()).getAllByRole('button', { name: /^看「/ })

function lunch(): Expense {
  const e = db.expenses.find((x) => x.id === SAMPLE_LEDGER.expenses.lunch)
  if (!e) throw new Error('fixture')
  return e
}

/** Copies of 市场午饭 so the list needs more than one page. */
function addSnacks(n: number): void {
  for (let i = 0; i < n; i++) {
    db.expenses.push({ ...lunch(), id: `snack-${i}`, description: `零食 ${i + 1}`, item_id: null })
  }
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('明细 — paging', () => {
  it('shows the newest page first and loads the rest with 再看更多', async () => {
    addSnacks(40)
    const total = db.expenses.filter((e) => e.split.mode !== 'personal' || e.payers[0]?.member_id === SAMPLE.members.me)
    const { user } = renderApp(path)
    expect(
      await within(await screen.findByRole('region', { name: '明细' })).findByText('先显示最近的 30 笔'),
    ).toBeInTheDocument()
    expect(rows()).toHaveLength(30)

    await user.click(within(list()).getByRole('button', { name: '再看更多' }))
    await waitFor(() => expect(rows()).toHaveLength(total.length))
    expect(within(list()).queryByRole('button', { name: '再看更多' })).not.toBeInTheDocument()
    expect(within(list()).getByText(new RegExp(`^${total.length} 笔 · `))).toBeInTheDocument()
  })

  it('needs no 再看更多 when everything fits', async () => {
    renderApp(path)
    await screen.findByRole('region', { name: '明细' })
    await waitFor(() => expect(rows().length).toBeGreaterThan(0))
    expect(within(list()).queryByRole('button', { name: '再看更多' })).not.toBeInTheDocument()
  })
})

describe('明细 — 导出 CSV', () => {
  function captureBlob(): { text: () => Promise<string>; name: () => string } {
    let blob: Blob | null = null
    let name = ''
    Object.assign(URL, { createObjectURL: () => 'blob:csv', revokeObjectURL: () => undefined })
    vi.spyOn(URL, 'createObjectURL').mockImplementation((b) => {
      blob = b as Blob
      return 'blob:csv'
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      name = this.download
    })
    return { text: () => (blob ? blob.text() : Promise.resolve('')), name: () => name }
  }

  it("downloads the ledger without anyone else's personal expenses", async () => {
    db.expenses.push({
      ...lunch(),
      id: 'he-personal',
      description: '小禾自己的耳机',
      payers: [{ member_id: SAMPLE.members.he, amount: 3300 }],
      split: { mode: 'personal', parts: [{ member_id: SAMPLE.members.he }] },
    })
    const file = captureBlob()
    const { user } = renderApp(path)
    const link = await within(await screen.findByRole('region', { name: '明细' })).findByRole('link', {
      name: '导出 CSV',
    })
    expect(link).toHaveAttribute('href', `/api/v1/books/${SAMPLE.bookId}/expenses.csv`)
    await user.click(link)

    expect(await screen.findByText('已导出')).toBeInTheDocument()
    expect(file.name()).toBe('示例之旅-账本.csv')
    const csv = await file.text()
    // (Blob.text() decodes UTF-8 and drops the BOM the file starts with.)
    expect(csv.split('\r\n')[0]).toBe(
      'id,date,description,category,amount,currency,charged_amount,charged_currency,effective_amount,settle_currency,split_mode,tax_refund_status,payers,participants',
    )
    expect(csv).toContain(',市场午饭,food,3300,JPY,,,160.05,CNY,equal,,阿树,阿树、小禾、团团')
    expect(csv).not.toContain('小禾自己的耳机')
  })

  it('says so in words when the export fails', async () => {
    captureBlob()
    server.use(http.get(api('/books/:bookId/expenses.csv'), () => apiError('internal')))
    const { user } = renderApp(path)
    await user.click(
      await within(await screen.findByRole('region', { name: '明细' })).findByRole('link', { name: '导出 CSV' }),
    )
    expect(await screen.findByText('服务器出了点问题，过一会儿再试。')).toBeInTheDocument()
  })
})
