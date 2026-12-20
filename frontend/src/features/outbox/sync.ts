import { isApiError } from '@/api/errors'
import type { ExpenseFields } from '@/api/expenses'
import type { OutboxStore, QueuedError, QueuedExpense, QueuedReceipt } from './store'

/**
 * Sending the outbox (README "Offline"). Rules, in order of importance:
 *
 * 1. Never send twice: every try of an expense carries the same
 *    `Idempotency-Key` and the same body, so the server returns the first
 *    result. The server remembers a key for 24 hours (api.md 幂等): a try that
 *    may have arrived more than `REPLAY_WINDOW` ago is not repeated on its own
 *    (state `check`), the person decides.
 * 2. Never lose one: only a success removes it. A refusal (4xx) keeps it as
 *    `failed` with the reason; a 401 keeps everything and waits for a login;
 *    no answer or a server error (5xx, 429) waits and tries again, slower each time.
 * 3. Never send someone's expense under another account: only the items of
 *    the person logged in now are sent (and shown).
 */

/** Below the server's 24 hours, with room for clocks that disagree. */
export const REPLAY_WINDOW = 23 * 60 * 60_000
/** After this many server errors in a row, a waiting item is shown as 没记上 (it can still be sent again). */
export const MAX_SERVER_ERRORS = 6

export interface SyncDeps {
  store: OutboxStore
  /** Who is logged in now; null or undefined: nobody (or not known): nothing is sent. */
  owner: string | null | undefined
  now: () => number
  /** Ignore the wait between tries: the network just came back, or the person asked (现在同步). */
  force?: boolean
  createExpense: (
    bookId: string,
    body: ExpenseFields,
    key: string,
  ) => Promise<{ id: string; changeSetId: string | null }>
  uploadReceipt: (
    bookId: string,
    receipt: QueuedReceipt,
    expenseId: string,
    changeSetId: string | null,
    key: string,
  ) => Promise<void>
  /** Called with each item while it is on its way (null when done), for the 正在同步 tag. */
  onSending?: (key: string | null) => void
  /** An expense (or its receipt) went in: refresh that book's ledger. */
  onSynced?: (bookId: string) => void
}

/** `done`: nothing left to try now; `offline`: stopped, no answer; `login`: stopped, the session ended. */
export type SyncOutcome = 'done' | 'offline' | 'login' | 'nobody'

type Failure = 'retry' | 'login' | 'refused'

/** How a failed try is handled. Anything but an answer from the server counts as "no answer". */
export function failureOf(err: unknown): Failure {
  if (!isApiError(err) || err.code === 'network') return 'retry'
  if (err.code === 'unauthenticated') return 'login'
  if (err.status === 429 || err.status === 408 || err.status >= 500) return 'retry'
  return 'refused'
}

function errorOf(err: unknown): QueuedError {
  if (!isApiError(err)) return { status: 0, code: 'unknown' }
  const rule = typeof err.details.rule === 'string' ? err.details.rule : undefined
  return { status: err.status, code: err.code, ...(rule ? { rule } : {}) }
}

/** 5 s, 10 s, 20 s … at most 5 minutes, with a little jitter so tabs do not move in step. */
export function backoff(tries: number, random = Math.random): number {
  const base = Math.min(5_000 * 2 ** Math.max(0, tries - 1), 5 * 60_000)
  return Math.round(base * (0.8 + 0.4 * random()))
}

/** The items of `owner`, oldest first. */
export async function itemsOf(store: OutboxStore, owner: string): Promise<QueuedExpense[]> {
  const all = await store.all()
  return all.filter((i) => i.owner === owner).sort((a, b) => a.createdAt - b.createdAt)
}

type Step = 'next' | 'stop-offline' | 'stop-login'

async function waitAgain(deps: SyncDeps, item: QueuedExpense, err: unknown): Promise<Step> {
  const tries = item.tries + 1
  const serverError = isApiError(err) && err.status >= 500
  const giveUp = serverError && tries >= MAX_SERVER_ERRORS
  await deps.store.put({
    ...item,
    tries,
    nextTryAt: deps.now() + backoff(tries),
    ...(giveUp ? { state: 'failed' as const, error: errorOf(err) } : {}),
  })
  return giveUp ? 'next' : 'stop-offline'
}

async function sendExpense(deps: SyncDeps, item: QueuedExpense): Promise<{ step: Step; item: QueuedExpense }> {
  // Written down before it leaves: if the app dies mid-request, the next launch knows it may have arrived.
  const sent: QueuedExpense = { ...item, firstSentAt: item.firstSentAt ?? deps.now() }
  if (sent.firstSentAt !== item.firstSentAt) await deps.store.put(sent)
  try {
    const res = await deps.createExpense(sent.bookId, sent.body, sent.key)
    const created = { ...sent, created: { expenseId: res.id, changeSetId: res.changeSetId }, error: null }
    if (created.receipt) await deps.store.put(created)
    else await deps.store.remove(sent.key)
    deps.onSynced?.(sent.bookId)
    return { step: 'next', item: created }
  } catch (err) {
    const kind = failureOf(err)
    if (kind === 'login') return { step: 'stop-login', item: sent }
    if (kind === 'retry') return { step: await waitAgain(deps, sent, err), item: sent }
    await deps.store.put({ ...sent, state: 'failed', error: errorOf(err) })
    return { step: 'next', item: sent }
  }
}

async function sendReceipt(deps: SyncDeps, item: QueuedExpense): Promise<Step> {
  const { created, receipt } = item
  if (!created || !receipt) return 'next'
  const send = (changeSet: string | null, key: string) =>
    deps.uploadReceipt(item.bookId, receipt, created.expenseId, changeSet, key)
  try {
    try {
      await send(created.changeSetId, `${item.key}-r`)
    } catch (err) {
      // The expense's change set closed meanwhile: the receipt goes in on its own (another key: another request).
      if (!(isApiError(err) && err.details.rule === 'change_set_not_appendable')) throw err
      await send(null, `${item.key}-r2`)
    }
    await deps.store.remove(item.key)
    deps.onSynced?.(item.bookId)
    return 'next'
  } catch (err) {
    const kind = failureOf(err)
    if (kind === 'login') return 'stop-login'
    if (kind === 'retry') return waitAgain(deps, item, err)
    await deps.store.put({ ...item, state: 'failed', error: errorOf(err) })
    return 'next'
  }
}

/** One item. One still waiting for its next try holds back the ones after it, so they go in order. */
async function syncItem(deps: SyncDeps, item: QueuedExpense): Promise<Step> {
  if (item.state !== 'waiting') return 'next'
  if (!deps.force && item.nextTryAt > deps.now()) return 'stop-offline'
  if (!item.created && item.firstSentAt !== null && deps.now() - item.firstSentAt > REPLAY_WINDOW) {
    await deps.store.put({ ...item, state: 'check' })
    return 'next'
  }
  deps.onSending?.(item.key)
  try {
    let current = item
    if (!current.created) {
      const res = await sendExpense(deps, current)
      if (res.step !== 'next' || !res.item.created) return res.step
      current = res.item
    }
    return await sendReceipt(deps, current)
  } finally {
    deps.onSending?.(null)
  }
}

/**
 * Send what is due, oldest first. Stops at the first try without an answer
 * (the network is still down: the rest would fail too) or at a 401.
 */
export async function syncOutbox(deps: SyncDeps): Promise<SyncOutcome> {
  if (!deps.owner) return 'nobody'
  for (const item of await itemsOf(deps.store, deps.owner)) {
    const step = await syncItem(deps, item)
    if (step === 'stop-offline') return 'offline'
    if (step === 'stop-login') return 'login'
  }
  return 'done'
}
