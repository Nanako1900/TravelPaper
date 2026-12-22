import { newIdempotencyKey } from '@/lib/idempotencyKey'
import type { Transfer } from './types'

type Payment = Pick<Transfer, 'from_member_id' | 'to_member_id' | 'amount'>

/**
 * The `Idempotency-Key` of each 已收到 that has not gone through yet, by book,
 * people, amount and who is logged in. A retry sends the same key, so a
 * payment whose answer got lost is not recorded twice. Kept in localStorage,
 * so a reload keeps it too; in memory when storage is full or blocked.
 */
const PREFIX = 'tp:receipt:'
const memory = new Map<string, string>()

/** `run` with localStorage, or `otherwise` where it does not work. */
function stored<T>(run: (s: Storage) => T, otherwise: T): T {
  try {
    return run(window.localStorage)
  } catch {
    return otherwise
  }
}

const paymentId = (bookId: string, p: Payment) =>
  `${PREFIX}${[bookId, p.from_member_id, p.to_member_id, p.amount.amount, p.amount.currency].join(':')}:`

function drop(id: string): void {
  memory.delete(id)
  stored((s) => s.removeItem(id), undefined)
}

/** The key of an earlier try that did not go through, if any. */
export function pendingReceiptKey(owner: string, bookId: string, p: Payment): string | null {
  const id = paymentId(bookId, p) + owner
  return memory.get(id) ?? stored((s) => s.getItem(id), null)
}

export function newReceiptKey(owner: string, bookId: string, p: Payment): string {
  const id = paymentId(bookId, p) + owner
  const key = newIdempotencyKey()
  drop(id)
  const kept = stored((s) => (s.setItem(id, key), true), false)
  if (!kept) memory.set(id, key)
  return key
}

/** It went through, or was taken back: the same people and amount later is another payment. */
export function forgetReceiptKey(owner: string, bookId: string, p: Payment): void {
  drop(paymentId(bookId, p) + owner)
}

/** Forget the keys of payments the book no longer suggests: they were settled some other way. */
export function keepReceiptKeys(bookId: string, suggested: readonly Payment[]): void {
  const open = suggested.map((p) => paymentId(bookId, p))
  const ids = [...memory.keys(), ...stored((s) => Object.keys(s), [])]
  for (const id of ids) if (id.startsWith(`${PREFIX}${bookId}:`) && !open.some((o) => id.startsWith(o))) drop(id)
}
