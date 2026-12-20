import { writeExpense, type ExpenseFields, type ExpenseWriteResult } from '@/api/expenses'
import { browserOffline } from '@/lib/network'
import { outboxChanged, outboxStore, type OutboxStore, type QueuedExpense, type QueuedReceipt } from './store'
import { failureOf } from './sync'

/** 记一笔 waits this long for the server; then the expense is kept in the outbox and the sheet says so. */
export const SLOW_MS = 8_000
/** A receipt bigger than this is not kept on the phone (the expense still is). */
export const MAX_RECEIPT_BYTES = 10 * 1024 * 1024

/** A fresh `Idempotency-Key` (openapi: 1–128 printable ASCII characters). */
export function newIdempotencyKey(): string {
  const c = globalThis.crypto
  if (typeof c?.randomUUID === 'function') return `exp-${c.randomUUID()}`
  const bytes = new Uint8Array(16)
  c.getRandomValues(bytes)
  return `exp-${[...bytes].map((b) => b.toString(16).padStart(2, '0')).join('')}`
}

/** Whether a picked receipt can wait on the phone with its expense. */
export function receiptFits(file: File | null): boolean {
  return !file || file.size <= MAX_RECEIPT_BYTES
}

async function receiptOf(file: File | null): Promise<QueuedReceipt | null> {
  if (!file || !receiptFits(file)) return null
  // Bytes, not a Blob: every IndexedDB keeps an ArrayBuffer (older iOS did not keep Blobs).
  return { bytes: await file.arrayBuffer(), name: file.name, type: file.type, lastModified: file.lastModified }
}

export interface NewItem {
  key: string
  owner: string
  bookId: string
  body: ExpenseFields
  receipt: File | null
  /** When a try went out without an answer; null: never sent. */
  sentAt: number | null
  now?: number
}

export async function enqueue(store: OutboxStore, n: NewItem): Promise<QueuedExpense> {
  const now = n.now ?? Date.now()
  const item: QueuedExpense = {
    key: n.key,
    owner: n.owner,
    bookId: n.bookId,
    body: n.body,
    createdAt: now,
    state: 'waiting',
    firstSentAt: n.sentAt,
    tries: 0,
    // A try may still be on its way: give it time before sending the same key again.
    nextTryAt: n.sentAt === null ? now : now + 15_000,
    error: null,
    receipt: await receiptOf(n.receipt),
    created: null,
  }
  await store.put(item)
  outboxChanged()
  return item
}

/** A try that answered after its expense was put in the outbox: the outbox has nothing left to send for it. */
async function settleLate(store: OutboxStore, key: string, res: ExpenseWriteResult): Promise<void> {
  const item = (await store.all()).find((i) => i.key === key)
  if (!item || item.created || !res.expense) return
  if (item.receipt) await store.put({ ...item, created: { expenseId: res.expense.id, changeSetId: res.changeSetId } })
  else await store.remove(key)
  outboxChanged()
}

const SLOW = Symbol('slow')

export interface CreateOptions {
  bookId: string
  body: ExpenseFields
  /** The person logged in (`me.id`); without one nothing is kept for later. */
  owner: string | null | undefined
  receipt: File | null
  store?: OutboxStore | null
  send?: typeof writeExpense
  slowMs?: number
  /** After a late answer settled an item. */
  onLate?: () => void
}

/**
 * 记一笔: send the new expense with an `Idempotency-Key`. Without a network,
 * without an answer, after a server error, or when the answer takes longer
 * than `SLOW_MS`, the expense goes into the outbox under the same key (so
 * the try that may have arrived and every later one count once) and the
 * result says `queued`. A refusal (4xx) is thrown as before: the sheet shows it.
 */
export async function createOrQueue(o: CreateOptions): Promise<ExpenseWriteResult> {
  const store = o.store === undefined ? outboxStore() : o.store
  const send = o.send ?? writeExpense
  const key = newIdempotencyKey()
  const owner = o.owner
  if (!store || !owner) return send(o.bookId, { kind: 'create', body: o.body, idempotencyKey: key })
  const queue = async (sentAt: number | null) => {
    await enqueue(store, { key, owner, bookId: o.bookId, body: o.body, receipt: o.receipt, sentAt })
    return { expense: null, changeSetId: null, queued: key }
  }
  if (browserOffline()) return queue(null)
  const attempt = send(o.bookId, { kind: 'create', body: o.body, idempotencyKey: key })
  let timer: ReturnType<typeof setTimeout> | undefined
  const slow = new Promise<typeof SLOW>((r) => (timer = setTimeout(() => r(SLOW), o.slowMs ?? SLOW_MS)))
  try {
    const first = await Promise.race([attempt, slow])
    if (first !== SLOW) return first
  } catch (err) {
    // A 401 or a refusal is said in the sheet; only "no answer" and server trouble wait in the outbox.
    if (failureOf(err) !== 'retry') throw err
    return queue(Date.now())
  } finally {
    clearTimeout(timer)
  }
  const queued = await queue(Date.now())
  attempt.then(
    (res) => settleLate(store, key, res).then(() => o.onLate?.()),
    () => undefined,
  )
  return queued
}
