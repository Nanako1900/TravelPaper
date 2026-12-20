import { useSyncExternalStore } from 'react'

/**
 * What the first screen needs to know about the expenses waiting to be sent
 * (features/outbox, loaded lazily, keeps it up to date): how many belong to
 * the person logged in, whether they are being sent, and whether sending
 * waits for a login. Small on purpose: it is in the entry chunk.
 */
export interface OutboxSummary {
  /** Unsent expenses of the person logged in (all books). */
  count: number
  syncing: boolean
  /** The session ended: nothing is sent until the same person logs in again. */
  needsLogin: boolean
  /** Expenses kept on this phone for someone who is not logged in now (never shown, never sent). */
  othersWaiting: boolean
}

let summary: OutboxSummary = { count: 0, syncing: false, needsLogin: false, othersWaiting: false }
let syncNow: (() => void) | null = null
const listeners = new Set<() => void>()

export function outboxSummary(): OutboxSummary {
  return summary
}

export function setOutboxSummary(next: OutboxSummary): void {
  const same = (Object.keys(next) as (keyof OutboxSummary)[]).every((k) => next[k] === summary[k])
  if (same) return
  summary = next
  listeners.forEach((l) => l())
}

const subscribe = (fn: () => void) => {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

export function useOutboxSummary(): OutboxSummary {
  return useSyncExternalStore(subscribe, outboxSummary, outboxSummary)
}

/** Set by the outbox once it runs; 「现在同步」 calls it. */
export function setOutboxSyncer(fn: (() => void) | null): void {
  syncNow = fn
}

export function syncOutboxNow(): void {
  syncNow?.()
}
