import type { AiConnection } from '@/api/ai.types'

/** Where the viewer's AI stands with this book: none connected, connected but not to this book, or ready. */
export type AiReach = { kind: 'none' | 'notThisBook' } | { kind: 'ready'; client: string }

export function aiReach(connections: AiConnection[], bookId: string): AiReach {
  if (connections.length === 0) return { kind: 'none' }
  const writer = connections.find((c) => c.access === 'write' && c.book_ids.includes(bookId))
  return writer ? { kind: 'ready', client: writer.client_name } : { kind: 'notThisBook' }
}
