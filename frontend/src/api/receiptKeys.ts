import { newIdempotencyKey } from '@/lib/idempotencyKey'
import type { Transfer } from './types'

type Payment = Pick<Transfer, 'from_member_id' | 'to_member_id' | 'amount'>

/**
 * The `Idempotency-Key` of each 已收到 that has not gone through yet, by book,
 * people and amount. A retry sends the same key, so a payment whose answer
 * got lost is not recorded twice. Kept outside the page, so leaving 账本 and
 * coming back keeps it too.
 */
const keys = new Map<string, string>()

const idOf = (bookId: string, p: Payment) =>
  [bookId, p.from_member_id, p.to_member_id, p.amount.amount, p.amount.currency].join(':')

export function receiptKey(bookId: string, p: Payment): string {
  const id = idOf(bookId, p)
  const key = keys.get(id) ?? newIdempotencyKey()
  keys.set(id, key)
  return key
}

/** It went through: the same people and amount later is another payment. */
export function forgetReceiptKey(bookId: string, p: Payment): void {
  keys.delete(idOf(bookId, p))
}

/** Forget the keys of payments the book no longer suggests: they were settled some other way. */
export function keepReceiptKeys(bookId: string, suggested: readonly Payment[]): void {
  const open = new Set(suggested.map((p) => idOf(bookId, p)))
  for (const id of keys.keys()) if (id.startsWith(`${bookId}:`) && !open.has(id)) keys.delete(id)
}
