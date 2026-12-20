import type { Attention } from '@/api/types'
import { routes } from '@/app/paths'
import { copy } from '@/copy'

/**
 * 提醒 kind `inbox_pending` (GET /me/attention): the server sends one per
 * file waiting in my 待整理, target type `attachment`, no subject. The
 * reminder list words and links it with these.
 */
export function isInboxAttention(a: Pick<Attention, 'kind'>): boolean {
  return (a.kind as string) === 'inbox_pending'
}

export function inboxAttentionText(): string {
  return copy.inbox.attention
}

/** Every such reminder leads to the book's 待整理, where the file is. */
export function inboxAttentionPath(a: { target: { book_id: string } }): string {
  return routes.inbox(a.target.book_id)
}
