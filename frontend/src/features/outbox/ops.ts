import { outboxChanged, outboxStore, type OutboxStore, type QueuedExpense } from './store'
import { sendingKey } from './runtime'

/**
 * What a person can do with an unsent expense (账本 · 还没同步). Each change
 * is written, then every tab is told (`outboxChanged`), which also starts a sync.
 */

async function find(store: OutboxStore, key: string): Promise<QueuedExpense | undefined> {
  return (await store.all()).find((i) => i.key === key)
}

/** 丢掉这笔 / 撤回这笔. Refused (false) while that very expense is on its way: it may arrive. */
export async function discardQueued(key: string, store = outboxStore()): Promise<boolean> {
  if (!store || sendingKey() === key) return false
  await store.remove(key)
  outboxChanged()
  return true
}

/**
 * Send it again: after 没记上 (the person may have fixed the cause, e.g. was
 * added back to the book), or after 请核对 when they checked the 明细 and it
 * is not there. The key stays the same: if the first try did arrive after all
 * and the server still remembers it, this returns that expense instead of a second one.
 */
export async function retryQueued(key: string, store = outboxStore()): Promise<void> {
  const item = store && (await find(store, key))
  if (!store || !item) return
  // 请核对 → the person says it is not there: from now on it counts as never sent.
  const firstSentAt = item.state === 'check' ? null : item.firstSentAt
  await store.put({ ...item, state: 'waiting', tries: 0, nextTryAt: 0, error: null, firstSentAt })
  outboxChanged()
}

/** The expense is in, its receipt was refused: let the receipt go. */
export async function dropReceipt(key: string, store = outboxStore()): Promise<void> {
  const item = store && (await find(store, key))
  if (!store || !item?.created) return
  await store.remove(key)
  outboxChanged()
}

/** Logout confirmed with unsent expenses (「仍然退出」): they are thrown away, as the warning said. */
export async function discardOwner(owner: string, store = outboxStore()): Promise<void> {
  if (!store) return
  for (const item of await store.all()) if (item.owner === owner) await store.remove(item.key)
  outboxChanged()
}

/** How many unsent expenses `owner` has on this phone (for the logout warning). */
export async function countOwner(owner: string, store = outboxStore()): Promise<number> {
  if (!store) return 0
  return (await store.all().catch(() => [])).filter((i) => i.owner === owner).length
}
