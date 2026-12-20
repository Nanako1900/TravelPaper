import type { ExpenseFields } from '@/api/expenses'

/**
 * The outbox: expenses recorded with 记一笔 that the server has not confirmed
 * yet (README "Offline"). One record per expense, in IndexedDB
 * (`travelpaper-outbox`), so it survives the app being killed. Never part of
 * the query cache: nothing here is ever dropped by a new build, an old copy
 * or a change of person — only by sending it or by the person discarding it.
 */

/** A receipt photographed with the expense, uploaded after the expense is in. */
export interface QueuedReceipt {
  bytes: ArrayBuffer
  name: string
  type: string
  lastModified: number
}

export interface QueuedError {
  status: number
  code: string
  rule?: string
}

export interface QueuedExpense {
  /** Also the `Idempotency-Key` of every try: never changes once created. */
  key: string
  /** The person who recorded it: it is sent only while they are logged in, and shown only to them. */
  owner: string
  bookId: string
  /** Exactly what is sent, every time (the server compares it with the key). */
  body: ExpenseFields
  createdAt: number
  /**
   * `waiting`: to be sent; `failed`: the server refused it (`error` says why);
   * `check`: a try may have reached the server more than a day ago, beyond the
   * server's memory of the key — the person decides, so it is never doubled.
   */
  state: 'waiting' | 'failed' | 'check'
  /** When a try first went out without an answer (it may have arrived). null: never sent. */
  firstSentAt: number | null
  tries: number
  nextTryAt: number
  error: QueuedError | null
  receipt: QueuedReceipt | null
  /** The expense is in; only its receipt is left. */
  created: { expenseId: string; changeSetId: string | null } | null
}

export interface OutboxStore {
  all(): Promise<QueuedExpense[]>
  put(item: QueuedExpense): Promise<void>
  remove(key: string): Promise<void>
}

export function memoryOutboxStore(): OutboxStore & { items: Map<string, QueuedExpense> } {
  const items = new Map<string, QueuedExpense>()
  return {
    items,
    all: () => Promise.resolve([...items.values()].map((i) => structuredClone(i))),
    put: (item) => {
      items.set(item.key, structuredClone(item))
      return Promise.resolve()
    },
    remove: (key) => {
      items.delete(key)
      return Promise.resolve()
    },
  }
}

const DB_NAME = 'travelpaper-outbox'
const STORE = 'expenses'

function promised<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error ?? new Error('idb request failed'))
  })
}

/** IndexedDB, or null where there is none: then nothing is kept for later and 记一笔 needs the network. */
export function idbOutboxStore(): OutboxStore | null {
  if (typeof indexedDB === 'undefined') return null
  let opening: Promise<IDBDatabase> | null = null
  const open = () => {
    opening ??= new Promise<IDBDatabase>((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, 1)
      req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'key' })
      req.onsuccess = () => {
        const db = req.result
        db.onversionchange = () => {
          db.close()
          opening = null
        }
        db.onclose = () => {
          opening = null
        }
        resolve(db)
      }
      req.onerror = () => {
        opening = null
        reject(req.error ?? new Error('idb open failed'))
      }
    })
    return opening
  }
  const run = async <T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> => {
    const db = await open()
    const tx = db.transaction(STORE, mode)
    const result = promised(fn(tx.objectStore(STORE)))
    // A write counts only once it is on disk.
    if (mode === 'readwrite')
      await new Promise<void>((resolve, reject) => {
        tx.oncomplete = () => resolve()
        tx.onerror = () => reject(tx.error ?? new Error('idb write failed'))
        tx.onabort = () => reject(tx.error ?? new Error('idb write aborted'))
      })
    return result
  }
  return {
    all: () => run('readonly', (s) => s.getAll() as IDBRequest<QueuedExpense[]>),
    put: async (item) => {
      await run('readwrite', (s) => s.put(item))
    },
    remove: async (key) => {
      await run('readwrite', (s) => s.delete(key))
    },
  }
}

let shared: OutboxStore | null | undefined
const listeners = new Set<() => void>()
let channel: BroadcastChannel | null = null

/** The outbox of this browser (null: it cannot keep anything). Tests swap in a memory store. */
export function outboxStore(): OutboxStore | null {
  if (shared === undefined) shared = idbOutboxStore()
  return shared
}

export function setOutboxStore(store: OutboxStore | null | undefined): void {
  shared = store
}

/** Something in the outbox changed, here or in another tab of the app. */
export function onOutboxChange(fn: () => void): () => void {
  if (!channel && typeof BroadcastChannel !== 'undefined') {
    channel = new BroadcastChannel('tp-outbox')
    channel.onmessage = () => listeners.forEach((l) => l())
    // Node (tests) would otherwise wait for the channel before exiting; browsers have no unref.
    ;(channel as BroadcastChannel & { unref?: () => void }).unref?.()
  }
  listeners.add(fn)
  return () => listeners.delete(fn)
}

export function outboxChanged(): void {
  listeners.forEach((l) => l())
  channel?.postMessage('changed')
}
