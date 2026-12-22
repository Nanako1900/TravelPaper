import { screen, waitFor, within } from '@testing-library/react'
import { getResponse, http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { request } from '@/api/client'
import { newReceiptKey } from '@/api/receiptKeys'
import type { Transfer } from '@/api/types'
import { routes } from '@/app/paths'
import { db } from '@/mocks/db'
import type { StoredTransfer } from '@/mocks/fixtures/sampleLedger'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { handlers } from '@/mocks/handlers'
import { api, apiError } from '@/mocks/http'
import { server } from '@/mocks/server'
import { renderApp } from '@/test/render'
import { expectNet, viewAs, viewAsHe } from './testUtils'

const path = routes.ledger(SAMPLE.bookId)
const { me, he, tuan } = SAMPLE.members
const received = `/books/${SAMPLE.bookId}/transfers/received`
const cny = (amount: number) => ({ amount, currency: 'CNY' })
/** What 阿树 owes 小禾 in the 示例之旅. */
const OWED = 114202

const settle = () => screen.findByRole('region', { name: '怎么结清' })
/** The row of 怎么结清 that reads `text`. */
async function row(text: string): Promise<HTMLElement> {
  const li = (await within(await settle()).findByText(new RegExp(`^${text}`))).closest('li')
  if (!li) throw new Error(`no row ${text}`)
  return li
}
const receiveFromMe = async () => within(await row('阿树给你')).getByRole('button', { name: '已收到' })

function sent(patch: Partial<StoredTransfer> = {}): StoredTransfer {
  const at = new Date().toISOString()
  const t: StoredTransfer = {
    id: 'transfer-1',
    book_id: SAMPLE.bookId,
    version: 1,
    created_at: at,
    updated_at: at,
    updated_by_member_id: me,
    from_member_id: me,
    to_member_id: he,
    amount: cny(OWED),
    status: 'sent',
    ...patch,
  }
  db.transfers.push(t)
  return t
}

/** Record what each 已收到 sends; `answer` may replace the mock's own answer. */
function watch(answer: (n: number, request: Request) => Promise<Response | undefined> | undefined) {
  const seen: { key: string | null; ifMatch: string | null; body: unknown }[] = []
  server.use(
    http.post(api('/books/:bookId/transfers/received'), async ({ request: r }) => {
      seen.push({
        key: r.headers.get('Idempotency-Key'),
        ifMatch: r.headers.get('If-Match'),
        body: await r.clone().json(),
      })
      return answer(seen.length, r)
    }),
  )
  return seen
}

const receipt = { from_member_id: me, to_member_id: he, amount: cny(OWED) } as const

afterEach(() => vi.restoreAllMocks())

describe('已收到', () => {
  it('records a payment nobody marked in one step, with a key and no If-Match, and can be taken back', async () => {
    const seen = watch(() => undefined)
    viewAsHe()
    const { user } = renderApp(path)
    await user.click(await receiveFromMe())

    expect(await screen.findByText('已记下这笔收款')).toBeInTheDocument()
    expect(seen).toEqual([
      {
        key: expect.stringMatching(/\S/) as string,
        ifMatch: null,
        body: { from_member_id: me, to_member_id: he, amount: cny(OWED) },
      },
    ])
    expect(db.transfers).toHaveLength(1)
    expect(db.transfers[0]).toMatchObject({ status: 'confirmed', updated_by_member_id: he })
    await expectNet('阿树', '两清')
    expect(within(await row('阿树给你')).getByText('这笔收款是你记的，记错了可以撤回。')).toBeInTheDocument()

    await user.click(within(await row('阿树给你')).getByRole('button', { name: '撤回收款' }))
    expect(await screen.findByText('已撤回这笔收款')).toBeInTheDocument()
    expect(db.transfers).toHaveLength(0)
    expect(await receiveFromMe()).toBeEnabled()
  })

  it('takes it back from the toast too, and recording it again is a new request', async () => {
    const seen = watch(() => undefined)
    viewAsHe()
    const { user } = renderApp(path)
    await user.click(await receiveFromMe())
    const toast = (await screen.findByText('已记下这笔收款')).closest('[role=status]') as HTMLElement
    await user.click(within(toast).getByRole('button', { name: '撤回' }))
    expect(await screen.findByText('已撤回这笔收款')).toBeInTheDocument()
    expect(db.transfers).toHaveLength(0)

    await user.click(await receiveFromMe())
    await waitFor(() => expect(db.transfers).toHaveLength(1))
    expect(seen[1]?.key).not.toBe(seen[0]?.key)
  })

  it('when the answer got lost, a retry sends the same key and records nothing twice, also after leaving the page', async () => {
    const seen = watch(async (n, r) => {
      if (n > 1) return undefined
      await getResponse(handlers, r.clone())
      return HttpResponse.error()
    })
    viewAsHe()
    const first = renderApp(path)
    await first.user.click(await receiveFromMe())
    expect(await screen.findByText('连不上服务器，看看网络再试。')).toBeInTheDocument()
    expect(db.transfers).toHaveLength(1)
    // Still on the page with what it knew: try again.
    await first.user.click(await receiveFromMe())
    expect(await screen.findByText('已记下这笔收款')).toBeInTheDocument()
    expect(seen).toHaveLength(2)
    expect(seen[1]?.key).toBe(seen[0]?.key)
    expect(db.transfers).toHaveLength(1)
  })

  it('records it again under a new key when the lost one was taken back elsewhere meanwhile', async () => {
    const seen = watch(async (n, r) => {
      if (n > 1) return undefined
      await getResponse(handlers, r.clone())
      return HttpResponse.error()
    })
    viewAsHe()
    const { user } = renderApp(path)
    await user.click(await receiveFromMe())
    expect(await screen.findByText('连不上服务器，看看网络再试。')).toBeInTheDocument()
    const lost = db.transfers[0]?.id
    db.transfers = []

    await user.click(await receiveFromMe())
    expect(await screen.findByText('已记下这笔收款')).toBeInTheDocument()
    expect(seen.map((s) => s.key === seen[0]?.key)).toEqual([true, true, false])
    expect(db.transfers).toHaveLength(1)
    expect(db.transfers[0]?.id).not.toBe(lost)
  })

  it('forgets the key once it went through, was taken back, or is no longer suggested', async () => {
    const kept = () => Object.keys(localStorage).filter((k) => k.startsWith('tp:receipt:'))
    const fail = watch((n) => (n === 1 ? Promise.resolve(apiError('internal')) : undefined))
    viewAsHe()
    const { user, unmount } = renderApp(path)
    await user.click(await receiveFromMe())
    await screen.findByText('服务器出了点问题，过一会儿再试。')
    expect(kept()).toHaveLength(1)
    await user.click(await receiveFromMe())
    await screen.findByText('已记下这笔收款')
    expect(fail).toHaveLength(2)
    expect(kept()).toHaveLength(0)
    unmount()

    // Another try of the same payment is left over when the page opens: 阿树 is even now, so it goes.
    newReceiptKey(db.user.id, SAMPLE.bookId, receipt)
    renderApp(path)
    await row('阿树给你')
    await waitFor(() => expect(kept()).toHaveLength(0))
    newReceiptKey(db.user.id, SAMPLE.bookId, receipt)
    await user.click(within(await row('阿树给你')).getByRole('button', { name: '撤回收款' }))
    await screen.findByText('已撤回这笔收款')
    expect(kept()).toHaveLength(0)
  })

  it('works, and still retries with the same key, where storage is blocked', async () => {
    const blocked = () => {
      throw new DOMException('blocked', 'SecurityError')
    }
    for (const m of ['getItem', 'setItem', 'removeItem'] as const)
      vi.spyOn(Storage.prototype, m).mockImplementation(blocked)
    const seen = watch((n) => (n === 1 ? Promise.resolve(apiError('internal')) : undefined))
    viewAsHe()
    const { user } = renderApp(path)
    await user.click(await receiveFromMe())
    await screen.findByText('服务器出了点问题，过一会儿再试。')
    await user.click(await receiveFromMe())
    expect(await screen.findByText('已记下这笔收款')).toBeInTheDocument()
    expect(seen[1]?.key).toBe(seen[0]?.key)
    expect(db.transfers).toHaveLength(1)
  })

  it('keeps the key after leaving 账本 and coming back when the server did not record it', async () => {
    const seen = watch((n) => (n === 1 ? Promise.resolve(apiError('internal')) : undefined))
    viewAsHe()
    const first = renderApp(path)
    await first.user.click(await receiveFromMe())
    expect(await screen.findByText('服务器出了点问题，过一会儿再试。')).toBeInTheDocument()
    first.unmount()

    const again = renderApp(path)
    await again.user.click(await receiveFromMe())
    expect(await screen.findByText('已记下这笔收款')).toBeInTheDocument()
    expect(seen[1]?.key).toBe(seen[0]?.key)
    expect(db.transfers).toHaveLength(1)
  })

  it('confirms the 已转 marked meanwhile instead of adding one, and offers no 撤回 for it', async () => {
    viewAsHe()
    const { user } = renderApp(path)
    const button = await receiveFromMe()
    sent()
    await user.click(button)
    const toast = (await screen.findByText('对方已经标过已转，已确认收到那一笔')).closest(
      '[role=status]',
    ) as HTMLElement
    expect(within(toast).queryByRole('button', { name: '撤回' })).not.toBeInTheDocument()
    expect(db.transfers).toHaveLength(1)
    expect(db.transfers[0]).toMatchObject({ id: 'transfer-1', status: 'confirmed', version: 2 })
    await waitFor(async () => expect(within(await row('阿树给你')).queryByRole('button')).not.toBeInTheDocument())
  })

  it('points at the 已转 of another amount and records nothing', async () => {
    const seen = watch(() => undefined)
    viewAsHe()
    const { user } = renderApp(path)
    const button = await receiveFromMe()
    sent({ amount: cny(10000) })
    await user.click(button)

    const alert = await within(await settle()).findByRole('alert')
    expect(alert).toHaveTextContent('没有再记一笔')
    expect(alert).toHaveTextContent('阿树已经标了一笔 CN¥100.00 的已转，等你确认，和这次的金额对不上。')
    await user.click(await within(alert).findByRole('button', { name: '看那一笔' }))
    const marked = document.activeElement as HTMLElement
    expect(marked).toHaveTextContent('阿树给你 CN¥100.00')
    expect(seen).toHaveLength(1)
    expect(db.transfers).toHaveLength(1)
    expect(db.transfers[0]?.status).toBe('sent')

    await user.click(within(marked).getByRole('button', { name: '确认收到' }))
    await waitFor(() => expect(db.transfers[0]?.status).toBe('confirmed'))
    expect(within(await settle()).queryByRole('alert')).not.toBeInTheDocument()
  })

  it('says so and reads the balances again when more than what is owed is left', async () => {
    viewAsHe()
    const { user } = renderApp(path)
    const button = await receiveFromMe()
    sent({ id: 'paid', amount: cny(100000), status: 'confirmed', version: 2, updated_by_member_id: he })
    await user.click(button)
    expect(await screen.findByText('超过了现在还欠的数，没有记。余额已经刷新，核对一下。')).toBeInTheDocument()
    expect(db.transfers).toHaveLength(1)
    await expectNet('阿树', '-CN¥142.02')
  })

  it('is offered to the recipient only: not to the payer, not to a bystander', async () => {
    const first = renderApp(path)
    expect(await row('你给小禾')).toBeInTheDocument()
    expect(within(await settle()).queryByRole('button', { name: '已收到' })).not.toBeInTheDocument()
    first.unmount()

    const tuantuan = db.members.find((m) => m.id === tuan)
    if (tuantuan) tuantuan.claimed = true
    viewAs(tuan)
    renderApp(path)
    expect(within(await row('阿树给小禾')).getByText('等阿树标为已转')).toBeInTheDocument()
    expect(within(await settle()).queryByRole('button', { name: '已收到' })).not.toBeInTheDocument()
  })

  it('is not there in an archived book', async () => {
    const book = db.books[0]
    if (book) book.archived = true
    viewAsHe()
    renderApp(path)
    expect(await row('阿树给你')).toBeInTheDocument()
    expect(within(await settle()).queryByRole('button', { name: '已收到' })).not.toBeInTheDocument()
  })
})

describe('mock POST /transfers/received follows the contract', () => {
  const body = { from_member_id: me, to_member_id: he, amount: cny(100) }
  const post = (patch: object = {}, opts: { idempotencyKey?: string; ifMatch?: number } = { idempotencyKey: 'k1' }) =>
    request<Transfer>(received, { method: 'POST', body: { ...body, ...patch }, ...opts })

  it('needs the key, refuses If-Match, and only the recipient may call it', async () => {
    await expect(post({}, {})).rejects.toMatchObject({ code: 'invalid_request' })
    await expect(post({}, { idempotencyKey: 'k1', ifMatch: 1 })).rejects.toMatchObject({ code: 'invalid_request' })
    // As 阿树: money for 小禾 is not mine to receive.
    await expect(post()).rejects.toMatchObject({ code: 'forbidden' })
    expect(db.transfers).toHaveLength(0)
  })

  it('answers the same key once: again the same, with another body refused', async () => {
    viewAsHe()
    const one = await post()
    const two = await post()
    expect(one.status).toBe(201)
    expect(two.data.id).toBe(one.data.id)
    await expect(post({ amount: cny(200) })).rejects.toMatchObject({ details: { rule: 'idempotency_key_reused' } })
    expect(db.transfers).toHaveLength(1)
  })

  it('refuses a second 已转 of the same amount and names the first', async () => {
    const mark = () => request<Transfer>(`/books/${SAMPLE.bookId}/transfers`, { method: 'POST', body })
    const first = await mark()
    await expect(mark()).rejects.toMatchObject({
      code: 'transfer_already_sent',
      details: { current: { id: first.data.id } },
    })
    expect(db.transfers).toHaveLength(1)
  })
})
