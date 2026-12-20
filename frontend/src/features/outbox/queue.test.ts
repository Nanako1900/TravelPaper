import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/errors'
import type { ExpenseWriteResult, writeExpense } from '@/api/expenses'
import type { Expense } from '@/api/types'
import { countOwner, discardOwner, discardQueued, retryQueued } from './ops'
import { createOrQueue, MAX_RECEIPT_BYTES, newIdempotencyKey } from './queue'
import { memoryOutboxStore } from './store'
import { sampleBody } from './testUtils'

const created = (id = 'e-1'): ExpenseWriteResult => ({ expense: { id } as Expense, changeSetId: 'cs-1' })

function offline(on: boolean) {
  vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(!on)
}

afterEach(() => vi.useRealTimers())

describe('记一笔: send now, or keep it for later', () => {
  it('online and answered: sent once with an Idempotency-Key, nothing kept', async () => {
    const store = memoryOutboxStore()
    const send = vi.fn<typeof writeExpense>(async () => created())
    const res = await createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: null, store, send })
    expect(res.expense?.id).toBe('e-1')
    expect(send.mock.calls[0]![1]).toMatchObject({ kind: 'create', idempotencyKey: expect.stringMatching(/^exp-/) })
    expect(store.items.size).toBe(0)
  })

  it('the browser is offline: kept at once without trying, marked as never sent', async () => {
    offline(true)
    const store = memoryOutboxStore()
    const send = vi.fn<typeof writeExpense>()
    const res = await createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: null, store, send })
    expect(send).not.toHaveBeenCalled()
    const [item] = [...store.items.values()]
    expect(res).toEqual({ expense: null, changeSetId: null, queued: item!.key })
    expect(item).toMatchObject({ owner: 'a', bookId: 'b1', state: 'waiting', firstSentAt: null, body: sampleBody() })
  })

  it('no answer: kept under the key the lost try used', async () => {
    const store = memoryOutboxStore()
    const send = vi.fn<typeof writeExpense>(async () => {
      throw new ApiError(0, 'network', 'x')
    })
    const res = await createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: null, store, send })
    const [item] = [...store.items.values()]
    expect(res.queued).toBe(item!.key)
    expect(send.mock.calls[0]![1]).toMatchObject({ idempotencyKey: item!.key })
    expect(item!.firstSentAt).not.toBeNull()
  })

  it('a refusal is not kept: the sheet says why', async () => {
    const store = memoryOutboxStore()
    const send = vi.fn<typeof writeExpense>(async () => {
      throw new ApiError(422, 'rule_violation', 'x', { rule: 'date_outside_book' })
    })
    await expect(
      createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: null, store, send }),
    ).rejects.toMatchObject({ code: 'rule_violation' })
    expect(store.items.size).toBe(0)
  })

  it('a slow answer: kept after a while; when the answer comes after all, the outbox lets it go', async () => {
    const store = memoryOutboxStore()
    let answer: (r: ExpenseWriteResult) => void = () => undefined
    const send = vi.fn<typeof writeExpense>(() => new Promise((r) => (answer = r)))
    const onLate = vi.fn()
    const res = await createOrQueue({
      bookId: 'b1',
      body: sampleBody(),
      owner: 'a',
      receipt: null,
      store,
      send,
      slowMs: 5,
      onLate,
    })
    expect(res.queued).toBeTruthy()
    expect(store.items.size).toBe(1)
    answer(created())
    await vi.waitFor(() => expect(onLate).toHaveBeenCalled())
    expect(store.items.size).toBe(0)
  })

  it('keeps a receipt with it, up to a size; a bigger one is left out (the expense is still kept)', async () => {
    offline(true)
    const store = memoryOutboxStore()
    const small = new File([new Uint8Array(10)], 'r.jpg', { type: 'image/jpeg' })
    await createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: small, store })
    const big = { name: 'big.jpg', type: 'image/jpeg', size: MAX_RECEIPT_BYTES + 1, lastModified: 0 } as File
    await createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: big, store })
    const receipts = [...store.items.values()].map((i) => i.receipt?.name ?? null)
    expect(receipts.sort()).toEqual([null, 'r.jpg'].sort())
  })

  it('without a durable store or a known person nothing is kept: the write fails as before', async () => {
    offline(false)
    const send = vi.fn<typeof writeExpense>(async () => {
      throw new ApiError(0, 'network', 'x')
    })
    await expect(
      createOrQueue({ bookId: 'b1', body: sampleBody(), owner: 'a', receipt: null, store: null, send }),
    ).rejects.toMatchObject({ code: 'network' })
    const store = memoryOutboxStore()
    await expect(
      createOrQueue({ bookId: 'b1', body: sampleBody(), owner: null, receipt: null, store, send }),
    ).rejects.toMatchObject({ code: 'network' })
    expect(store.items.size).toBe(0)
  })

  it('makes keys the contract accepts, a new one each time', () => {
    const a = newIdempotencyKey()
    expect(a).toMatch(/^[!-~]{1,128}$/)
    expect(newIdempotencyKey()).not.toBe(a)
  })
})

describe('what a person can do with an unsent expense', () => {
  async function two() {
    offline(true)
    const store = memoryOutboxStore()
    await createOrQueue({ bookId: 'b1', body: sampleBody(1), owner: 'a', receipt: null, store })
    await createOrQueue({ bookId: 'b1', body: sampleBody(2), owner: 'b', receipt: null, store })
    return store
  }

  it('discards one; counts and discards (on a confirmed logout) only that person’s', async () => {
    const store = await two()
    expect(await countOwner('a', store)).toBe(1)
    await discardOwner('a', store)
    expect([...store.items.values()].map((i) => i.owner)).toEqual(['b'])
    const key = [...store.items.keys()][0]!
    expect(await discardQueued(key, store)).toBe(true)
    expect(store.items.size).toBe(0)
  })

  it('请核对 → 发出去: sent again under the same key, now counted as never sent', async () => {
    const store = await two()
    const item = [...store.items.values()][0]!
    await store.put({ ...item, state: 'check', firstSentAt: 1 })
    await retryQueued(item.key, store)
    expect(store.items.get(item.key)).toMatchObject({ key: item.key, state: 'waiting', firstSentAt: null })
  })
})
