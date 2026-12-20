import type { QueryClient } from '@tanstack/react-query'
import { uploadAttachment } from '@/api/attachments'
import { writeExpense, type ExpenseFields } from '@/api/expenses'
import { keys } from '@/api/keys'
import type { Me } from '@/api/types'
import { browserOffline } from '@/lib/network'
import { setOutboxSummary, setOutboxSyncer } from '@/lib/outboxSummary'
import { onOutboxChange, outboxChanged, outboxStore, type OutboxStore, type QueuedReceipt } from './store'
import { syncOutbox } from './sync'

/** The item on its way right now (for the 正在同步 tag). */
let sending: string | null = null
const sendingListeners = new Set<() => void>()

export function sendingKey(): string | null {
  return sending
}

export function onSendingChange(fn: () => void): () => void {
  sendingListeners.add(fn)
  return () => sendingListeners.delete(fn)
}

function setSending(key: string | null): void {
  sending = key
  sendingListeners.forEach((l) => l())
}

const ownerIn = (client: QueryClient) => client.getQueryData<Me | null>(keys.me)?.id ?? null

async function createExpense(bookId: string, body: ExpenseFields, key: string) {
  const res = await writeExpense(bookId, { kind: 'create', body, idempotencyKey: key })
  if (!res.expense) throw new Error('no expense in the answer')
  return { id: res.expense.id, changeSetId: res.changeSetId }
}

async function uploadReceipt(
  bookId: string,
  r: QueuedReceipt,
  expenseId: string,
  changeSetId: string | null,
  key: string,
): Promise<void> {
  const file = new File([r.bytes], r.name, { type: r.type, lastModified: r.lastModified })
  await uploadAttachment(bookId, file, {
    target: { type: 'expense', id: expenseId },
    changeSet: changeSetId ?? undefined,
    idempotencyKey: key,
  })
}

/** One sync at a time across this browser's tabs where the browser can tell (Web Locks). */
function exclusive<T>(fn: () => Promise<T>): Promise<T> {
  const locks = (navigator as Navigator & { locks?: LockManager }).locks
  return locks ? (locks.request('tp-outbox', fn) as Promise<T>) : fn()
}

/**
 * Runs the outbox while the app is open (README "Offline"): sends when the
 * app starts, when the network comes back, when the app comes to the front,
 * when someone logs in, after 记一笔 queued something, on 现在同步, and
 * when the next retry is due. Keeps `lib/outboxSummary` up to date.
 */
export function startOutbox(client: QueryClient, store: OutboxStore | null = outboxStore()): () => void {
  if (!store) return () => undefined
  let running = false
  let again: boolean | null = null
  let needsLogin = false
  let timer: ReturnType<typeof setTimeout> | undefined
  let stopped = false

  const refresh = async () => {
    const all = await store.all().catch(() => [])
    const me = ownerIn(client)
    const mine = me ? all.filter((i) => i.owner === me) : []
    setOutboxSummary({
      count: mine.length,
      syncing: sending !== null,
      needsLogin: needsLogin && mine.length > 0,
      othersWaiting: all.some((i) => i.owner !== me),
    })
    return mine
  }

  const scheduleNext = (items: Awaited<ReturnType<typeof refresh>>) => {
    clearTimeout(timer)
    const due = items.filter((i) => i.state === 'waiting').map((i) => i.nextTryAt)
    if (stopped || due.length === 0) return
    timer = setTimeout(() => void run(false), Math.max(1000, Math.min(...due) - Date.now()))
  }

  const run = async (force: boolean): Promise<void> => {
    // The browser knows it is offline: nothing would get through ('online' starts the next run).
    if (browserOffline()) return void refresh()
    if (running) {
      again = Boolean(again) || force
      return
    }
    running = true
    try {
      const outcome = await exclusive(() =>
        syncOutbox({
          store,
          owner: ownerIn(client),
          now: Date.now,
          force,
          createExpense,
          uploadReceipt,
          onSending: (key) => {
            setSending(key)
            void refresh()
          },
          onSynced: (bookId) => {
            void client.invalidateQueries({ queryKey: keys.ledger(bookId) })
            void client.invalidateQueries({ queryKey: keys.bookings(bookId) })
            void client.invalidateQueries({ queryKey: keys.attachments(bookId) })
            outboxChanged()
          },
        }),
      ).catch(() => 'offline' as const)
      needsLogin = outcome === 'login'
      // The session ended: ask who is logged in, so the app shows the login entry (the outbox stays).
      if (needsLogin) void client.invalidateQueries({ queryKey: keys.me, exact: true })
    } finally {
      running = false
      scheduleNext(await refresh())
      if (again !== null && !stopped) {
        const f = again
        again = null
        void run(f)
      }
    }
  }

  const onOnline = () => void run(true)
  const onVisible = () => {
    if (document.visibilityState === 'visible') void run(false)
  }
  window.addEventListener('online', onOnline)
  document.addEventListener('visibilitychange', onVisible)
  const stopChanges = onOutboxChange(() => void run(false))
  // Someone logged in (or the same person again after a 401): their items may go now.
  let lastOwner = ownerIn(client)
  const stopMe = client.getQueryCache().subscribe((e) => {
    if (e.type !== 'updated' || e.query.queryKey.length !== 1 || e.query.queryKey[0] !== 'me') return
    const next = ownerIn(client)
    if (next === lastOwner) return
    lastOwner = next
    void run(true)
  })
  setOutboxSyncer(() => void run(true))
  void run(false)
  return () => {
    stopped = true
    clearTimeout(timer)
    window.removeEventListener('online', onOnline)
    document.removeEventListener('visibilitychange', onVisible)
    stopChanges()
    stopMe()
    setOutboxSyncer(null)
  }
}
