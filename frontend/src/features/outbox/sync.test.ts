import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/errors'
import { enqueue } from './queue'
import { memoryOutboxStore, type QueuedExpense } from './store'
import { backoff, failureOf, MAX_SERVER_ERRORS, REPLAY_WINDOW, syncOutbox, type SyncDeps } from './sync'
import { sampleBody } from './testUtils'

const T0 = 1_000_000_000_000
const network = () => new ApiError(0, 'network', 'network error')

function setup(owner: string | null = 'person-a') {
  const store = memoryOutboxStore()
  let now = T0
  const sent: { key: string; amount: number }[] = []
  const created: Record<string, number> = {}
  const createExpense = vi.fn<SyncDeps['createExpense']>(async (_book, body, key) => {
    sent.push({ key, amount: body.amount.amount })
    // Like the server: one key, one expense.
    created[key] ??= Object.keys(created).length + 1
    return { id: `e-${created[key]}`, changeSetId: `cs-${created[key]}` }
  })
  const uploadReceipt = vi.fn<SyncDeps['uploadReceipt']>(async () => undefined)
  const onSynced = vi.fn()
  const deps = (over: Partial<SyncDeps> = {}): SyncDeps => ({
    store,
    owner,
    now: () => now,
    createExpense,
    uploadReceipt,
    onSynced,
    ...over,
  })
  const add = (n: Partial<Parameters<typeof enqueue>[1]> = {}) =>
    enqueue(store, {
      key: `k-${store.items.size + 1}`,
      owner: 'person-a',
      bookId: 'b1',
      body: sampleBody(),
      receipt: null,
      sentAt: null,
      now,
      ...n,
    })
  return { store, deps, add, sent, createExpense, uploadReceipt, onSynced, tick: (ms: number) => (now += ms) }
}

const items = async (s: ReturnType<typeof memoryOutboxStore>) =>
  (await s.all()).sort((a, b) => a.createdAt - b.createdAt)

describe('the outbox: sending expenses recorded without a network', () => {
  it('sends in the order they were recorded and removes each once the server has it', async () => {
    const t = setup()
    await t.add({ key: 'first', body: sampleBody(100) })
    t.tick(10)
    await t.add({ key: 'second', body: sampleBody(200) })
    expect(await syncOutbox(t.deps())).toBe('done')
    expect(t.sent).toEqual([
      { key: 'first', amount: 100 },
      { key: 'second', amount: 200 },
    ])
    expect(await t.store.all()).toEqual([])
    expect(t.onSynced).toHaveBeenCalledWith('b1')
  })

  it('sends the same key and the same body on every try, so a try that arrived counts once', async () => {
    const t = setup()
    await t.add({ key: 'k', body: sampleBody(1500) })
    t.createExpense.mockRejectedValueOnce(network()).mockRejectedValueOnce(network())
    expect(await syncOutbox(t.deps())).toBe('offline')
    t.tick(60_000)
    expect(await syncOutbox(t.deps())).toBe('offline')
    t.tick(60_000)
    expect(await syncOutbox(t.deps())).toBe('done')
    const calls = t.createExpense.mock.calls
    expect(calls).toHaveLength(3)
    expect(new Set(calls.map((c) => c[2]))).toEqual(new Set(['k']))
    expect(new Set(calls.map((c) => JSON.stringify(c[1])))).toHaveProperty('size', 1)
  })

  it('without an answer: keeps it, remembers it may have arrived, waits longer each time', async () => {
    const t = setup()
    await t.add({ key: 'k' })
    t.createExpense.mockRejectedValue(network())
    await syncOutbox(t.deps())
    const [first] = await items(t.store)
    expect(first).toMatchObject({ state: 'waiting', tries: 1, firstSentAt: T0 })
    expect(first!.nextTryAt).toBeGreaterThan(T0)
    // Not due yet: nothing is sent.
    await syncOutbox(t.deps())
    expect(t.createExpense).toHaveBeenCalledTimes(1)
    // The network came back (or 现在同步): sent at once.
    await syncOutbox(t.deps({ force: true }))
    expect(t.createExpense).toHaveBeenCalledTimes(2)
    expect(backoff(1, () => 0.5)).toBe(5_000)
    expect(backoff(3, () => 0.5)).toBe(20_000)
    expect(backoff(20, () => 0.5)).toBe(300_000)
  })

  it('an item waiting for its next try holds back the ones after it', async () => {
    const t = setup()
    await t.add({ key: 'a' })
    await t.add({ key: 'b' })
    t.createExpense.mockRejectedValueOnce(network())
    await syncOutbox(t.deps())
    await syncOutbox(t.deps())
    expect(t.createExpense.mock.calls.map((c) => c[2])).toEqual(['a'])
  })

  it.each([
    ['validation', new ApiError(400, 'invalid_request', 'x', { fields: ['amount'] })],
    ['removed from the book', new ApiError(403, 'forbidden', 'x')],
    ['book gone', new ApiError(404, 'not_found', 'x')],
    ['archived', new ApiError(409, 'book_archived', 'x')],
    ['a rule', new ApiError(422, 'rule_violation', 'x', { rule: 'date_outside_book' })],
  ])('a refusal (%s) keeps it as 没记上 with the reason and goes on with the next', async (_name, err) => {
    const t = setup()
    await t.add({ key: 'bad' })
    await t.add({ key: 'good' })
    t.createExpense.mockRejectedValueOnce(err)
    expect(await syncOutbox(t.deps())).toBe('done')
    const left = await items(t.store)
    expect(left).toHaveLength(1)
    expect(left[0]).toMatchObject({ key: 'bad', state: 'failed', error: { status: err.status, code: err.code } })
    if (err.details.rule) expect(left[0]!.error?.rule).toBe(err.details.rule)
    // Refused ones are not tried again on their own.
    await syncOutbox(t.deps({ force: true }))
    expect(t.createExpense).toHaveBeenCalledTimes(2)
  })

  it('a 401 stops everything and keeps the whole queue until a login', async () => {
    const t = setup()
    await t.add({ key: 'a' })
    await t.add({ key: 'b' })
    t.createExpense.mockRejectedValueOnce(new ApiError(401, 'unauthenticated', 'x'))
    expect(await syncOutbox(t.deps())).toBe('login')
    expect((await items(t.store)).map((i) => [i.key, i.state])).toEqual([
      ['a', 'waiting'],
      ['b', 'waiting'],
    ])
    expect(await syncOutbox(t.deps())).toBe('done')
    expect(await t.store.all()).toEqual([])
  })

  it('server trouble (5xx, 429) waits and tries again; after many in a row it says 没记上', async () => {
    const t = setup()
    await t.add({ key: 'k' })
    t.createExpense.mockRejectedValue(new ApiError(503, 'unavailable', 'x'))
    for (let i = 1; i < MAX_SERVER_ERRORS; i++) {
      expect(await syncOutbox(t.deps({ force: true }))).toBe('offline')
    }
    expect(await syncOutbox(t.deps({ force: true }))).toBe('done')
    expect((await items(t.store))[0]).toMatchObject({ state: 'failed', error: { status: 503 } })
    expect(failureOf(new ApiError(429, 'rate_limited', 'x'))).toBe('retry')
    expect(failureOf(new Error('boom'))).toBe('retry')
  })

  it('never sends a second time on its own when a try may have arrived longer ago than the server remembers keys', async () => {
    const t = setup()
    await t.add({ key: 'k', sentAt: T0 })
    t.tick(REPLAY_WINDOW + 1)
    expect(await syncOutbox(t.deps({ force: true }))).toBe('done')
    expect(t.createExpense).not.toHaveBeenCalled()
    expect((await items(t.store))[0]).toMatchObject({ state: 'check' })
  })

  it('an expense never sent can wait for days and still goes', async () => {
    const t = setup()
    await t.add({ key: 'k', sentAt: null })
    t.tick(3 * REPLAY_WINDOW)
    await syncOutbox(t.deps())
    expect(t.sent).toHaveLength(1)
  })

  it("only sends the items of the person logged in, and nobody's when nobody is", async () => {
    const t = setup('person-b')
    await t.add({ key: 'mine-a', owner: 'person-a' })
    await t.add({ key: 'mine-b', owner: 'person-b' })
    await syncOutbox(t.deps())
    expect(t.sent.map((s) => s.key)).toEqual(['mine-b'])
    expect((await t.store.all()).map((i) => i.key)).toEqual(['mine-a'])
    expect(await syncOutbox(t.deps({ owner: null }))).toBe('nobody')
    expect(t.createExpense).toHaveBeenCalledTimes(1)
  })

  it('uploads the receipt after the expense, in its change set, with its own stable key', async () => {
    const t = setup()
    const file = new File([new Uint8Array([1, 2, 3])], '小票.jpg', { type: 'image/jpeg' })
    await t.add({ key: 'k', receipt: file })
    t.uploadReceipt.mockRejectedValueOnce(network())
    expect(await syncOutbox(t.deps())).toBe('offline')
    // The expense is in; only the receipt waits. The expense is not sent again.
    expect((await items(t.store))[0]).toMatchObject({ created: { expenseId: 'e-1', changeSetId: 'cs-1' } })
    await syncOutbox(t.deps({ force: true }))
    expect(t.createExpense).toHaveBeenCalledTimes(1)
    expect(t.uploadReceipt).toHaveBeenCalledTimes(2)
    for (const call of t.uploadReceipt.mock.calls) {
      expect(call.slice(2)).toEqual(['e-1', 'cs-1', 'k-r'])
      expect(new Uint8Array(call[1].bytes)).toEqual(new Uint8Array([1, 2, 3]))
    }
    expect(await t.store.all()).toEqual([])
  })

  it('a receipt whose change set closed goes in on its own, under another key', async () => {
    const t = setup()
    await t.add({ key: 'k', receipt: new File(['x'], 'r.jpg', { type: 'image/jpeg' }) })
    t.uploadReceipt.mockRejectedValueOnce(
      new ApiError(422, 'rule_violation', 'x', { rule: 'change_set_not_appendable' }),
    )
    await syncOutbox(t.deps())
    expect(t.uploadReceipt.mock.calls.map((c) => [c[3], c[4]])).toEqual([
      ['cs-1', 'k-r'],
      [null, 'k-r2'],
    ])
    expect(await t.store.all()).toEqual([])
  })

  it('a refused receipt keeps the item as 没记上 (the expense itself is in)', async () => {
    const t = setup()
    await t.add({ key: 'k', receipt: new File(['x'], 'r.jpg', { type: 'image/jpeg' }) })
    t.uploadReceipt.mockRejectedValueOnce(new ApiError(413, 'payload_too_large', 'x'))
    await syncOutbox(t.deps())
    const [item] = (await t.store.all()) as QueuedExpense[]
    expect(item).toMatchObject({ state: 'failed', created: { expenseId: 'e-1' }, error: { code: 'payload_too_large' } })
  })
})
