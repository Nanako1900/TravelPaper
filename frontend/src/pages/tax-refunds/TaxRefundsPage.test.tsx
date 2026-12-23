import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Expense } from '@/api/types'
import { routes } from '@/app/paths'
import { db, resetDb } from '@/mocks/db'
import { SAMPLE_LEDGER } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { setScenario } from '@/mocks/scenario'
import { renderApp } from '@/test/render'
import { addDays } from '@/lib/time'

const path = routes.taxRefunds(SAMPLE.bookId)
const E = SAMPLE_LEDGER.expenses

const stored = (id: string) => db.expenses.find((e) => e.id === id) as Expense
const totals = () => screen.getByRole('region', { name: '按状态合计' })
const steps = (title: string) => screen.getByRole('group', { name: `「${title}」的退税` })
const row = (title: string) => {
  const li = screen.getByText(title).closest('li')
  if (!li) throw new Error(`no row ${title}`)
  return li
}

afterEach(() => {
  vi.useRealTimers()
})

describe('退税', () => {
  it('shows the three totals, one group per passport, and the hints in words', async () => {
    renderApp(path)
    const sum = await screen.findByRole('region', { name: '按状态合计' })
    expect(within(sum).getByText('待出境确认').nextElementSibling).toHaveTextContent('JP¥2,420')
    expect(within(sum).getByText('等退款').nextElementSibling).toHaveTextContent('JP¥1,500')
    expect(within(sum).getByText('已到账').nextElementSibling).toHaveTextContent('JP¥950')
    expect(within(sum).getByText('按登记的状态合计，没到门槛的也算在内，不等于在路上的退税。')).toBeInTheDocument()

    expect(screen.getByRole('heading', { name: '你的护照' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '小禾的护照' })).toBeInTheDocument()
    const drug = row('雾川药妆的小物')
    expect(drug).toHaveTextContent('这家店这天不含税合计 JP¥4,200，还差 JP¥800。满 JP¥5,000 才能退。')
    expect(drug).toHaveTextContent(/要在 \d+\/\d+ 前出境。/)
    // Below the threshold the estimate is only what it would be: the row does not contradict itself.
    expect(within(drug).getByText('够门槛的话预计退 JP¥420')).toBeInTheDocument()
    expect(within(drug).queryByText('预计退 JP¥420')).not.toBeInTheDocument()
    expect(within(row('雾川百货的外套')).getByText('预计退 JP¥2,000')).toBeInTheDocument()
    expect(within(row('雾川百货的外套')).getByText('只算你自己的')).toBeInTheDocument()
  })

  it('states Japan’s rules with the date they were checked', async () => {
    renderApp(path)
    const rules = await screen.findByRole('region', { name: '日本的退税规则' })
    expect(rules).toHaveTextContent('同一家店同一天不含税满 JP¥5,000 才能退。')
    expect(rules).toHaveTextContent('要在购买后 90 天内出境。')
    expect(rules).toHaveTextContent('核实于 2026-12-19')
  })

  it('advances one purchase to 海关已确认, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川药妆的小物')
    await user.click(within(steps('雾川药妆的小物')).getByRole('button', { name: '海关已确认' }))
    expect(await screen.findByText('已标为海关已确认')).toBeInTheDocument()
    await waitFor(() => expect(within(totals()).getByText('等退款').nextElementSibling).toHaveTextContent('JP¥1,920'))
    expect(stored(E.drugstore)).toMatchObject({ version: 2, tax_refund: { status: 'customs_confirmed' } })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(E.drugstore).tax_refund?.status).toBe('pending_customs'))
    expect(await within(steps('雾川药妆的小物')).findByRole('button', { name: '海关已确认' })).toBeInTheDocument()
  })

  it('asks for the amount that arrived, then counts it in the ledger', async () => {
    const { user } = renderApp(path)
    await screen.findByText('星原工坊的陶杯')
    await user.click(within(steps('星原工坊的陶杯')).getByRole('button', { name: '已到账' }))
    const sheet = await screen.findByRole('dialog', { name: '到账了多少' })
    const input = within(sheet).getByLabelText('实际到账金额（JPY）')
    expect(input).toHaveValue('1500')
    await user.clear(input)
    await user.click(within(sheet).getByRole('button', { name: '已到账' }))
    expect(await within(sheet).findByText('写一下到账多少')).toBeInTheDocument()
    // More than the tax-included price is refused, as the server does (400 tax_refund).
    await user.type(input, '16501')
    await user.click(within(sheet).getByRole('button', { name: '已到账' }))
    expect(await within(sheet).findByText('到账的不会比含税价 16500 JPY 还多，核对一下。')).toBeInTheDocument()
    await user.clear(input)
    await user.type(input, '1400')
    await user.click(within(sheet).getByRole('button', { name: '已到账' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    expect(await within(row('星原工坊的陶杯')).findByText('到账 JP¥1,400')).toBeInTheDocument()
    expect(within(totals()).getByText('已到账').nextElementSibling).toHaveTextContent('JP¥2,350')
    expect(stored(E.pottery).tax_refund).toMatchObject({ status: 'refunded', refunded: { amount: 1400 } })

    // The pottery's effective amount drops: 16,500 − 1,400 = 15,100 JPY → CN¥732.35.
    const { request } = await import('@/api/client')
    const res = await request<Expense>(`/books/${SAMPLE.bookId}/expenses/${E.pottery}`)
    expect(res.data.effective).toEqual({ amount: 73235, currency: 'CNY' })

    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(E.pottery).tax_refund?.status).toBe('customs_confirmed'))
  })

  it('marks one as 没退成, then undoes it', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川百货的外套')
    await user.click(within(steps('雾川百货的外套')).getByRole('button', { name: '没退成' }))
    expect(await screen.findByText('已标为没退成')).toBeInTheDocument()
    await waitFor(() =>
      expect(within(row('雾川百货的外套')).queryByRole('button', { name: '没退成' })).not.toBeInTheDocument(),
    )
    expect(within(row('雾川百货的外套')).getByText('没退成')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '撤回' }))
    await waitFor(() => expect(stored(E.coat).tax_refund?.status).toBe('pending_customs'))
  })

  it('keeps both versions on a conflict', async () => {
    const { user } = renderApp(path)
    await screen.findByText('雾川药妆的小物')
    const e = stored(E.drugstore)
    Object.assign(e, {
      version: 2,
      updated_by_member_id: SAMPLE.members.he,
      tax_refund: { ...e.tax_refund, status: 'failed' },
    })
    await user.click(within(steps('雾川药妆的小物')).getByRole('button', { name: '海关已确认' }))
    const alert = await within(row('雾川药妆的小物')).findByRole('alert')
    expect(alert).toHaveTextContent('小禾刚改过这条')
    expect(alert).toHaveTextContent('现在是"没退成"')
    await user.click(within(alert).getByRole('button', { name: '还是用我的' }))
    await waitFor(() => expect(stored(E.drugstore).tax_refund?.status).toBe('customs_confirmed'))
  })

  it('does not show someone else’s personal purchase', async () => {
    const book = db.books[0]
    if (book) book.me = SAMPLE.members.he
    renderApp(path)
    expect(await screen.findByRole('heading', { name: '阿树的护照' })).toBeInTheDocument()
    expect(screen.queryByText('雾川百货的外套')).not.toBeInTheDocument()
  })

  it('is read-only in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    renderApp(path)
    await screen.findByText('雾川药妆的小物')
    expect(screen.queryByRole('button', { name: '海关已确认' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '没退成' })).not.toBeInTheDocument()
  })

  it('shows the empty state, and lets me record one with 退税 already on', async () => {
    for (const e of db.expenses) e.tax_refund = null
    const { user } = renderApp(path)
    expect(await screen.findByText(/还没有要退税的东西/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '加一项' }))
    const sheet = await screen.findByRole('dialog', { name: '记一笔' })
    expect(within(sheet).getByRole('switch', { name: '退税' })).toHaveAttribute('aria-checked', 'true')
  })

  it('shows loading, then an error with 重试', async () => {
    setScenario('error')
    renderApp(path)
    expect(await screen.findByText('没能加载出来。')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })
})

describe('出境前先办退税', () => {
  /** Pretend today (at the destination) is `daysBefore` days before the last day of the trip. */
  function today(daysBefore: number): void {
    const end = db.books[0]?.end_date ?? ''
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(`${addDays(end, -daysBefore)}T03:00:00Z`)) // noon in Tokyo
  }

  it('is pinned on the departure day: who brings what, and how much each should get back', async () => {
    today(0)
    renderApp(path)
    const block = await screen.findByRole('region', { name: '出境前先办退税' })
    expect(block).toHaveTextContent(/今天 .+ 回程。/)
    expect(block).toHaveTextContent('你带 2 样去办')
    expect(block).toHaveTextContent('雾川药妆的小物、雾川百货的外套')
    // The drugstore purchase is still below the shop-day threshold: not counted as certain.
    expect(block).toHaveTextContent('预计退 JP¥2,000')
    expect(block).toHaveTextContent('还没到门槛的，凑够了才退 JP¥420')
    expect(block).toHaveTextContent('在托运行李之前办')
  })

  it('shows the day before, as tomorrow', async () => {
    today(1)
    renderApp(path)
    expect(await screen.findByRole('region', { name: '出境前先办退税' })).toHaveTextContent(/明天 .+ 回程。/)
  })

  it('is not there two days before, nor once everything passed customs', async () => {
    today(2)
    const { unmount } = renderApp(path)
    await screen.findByText('雾川药妆的小物')
    expect(screen.queryByRole('region', { name: '出境前先办退税' })).not.toBeInTheDocument()
    unmount()

    resetDb()
    today(0)
    for (const e of db.expenses)
      if (e.tax_refund?.status === 'pending_customs') e.tax_refund.status = 'customs_confirmed'
    renderApp(path)
    await screen.findByText('雾川药妆的小物')
    expect(screen.queryByRole('region', { name: '出境前先办退税' })).not.toBeInTheDocument()
  })
})
