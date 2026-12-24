import type { AiConnection } from '@/api/ai.types'
import type { BookListEntry } from '@/api/types'
import { ai as aiCopy } from '@/copy/ai'

const t = aiCopy.card

/** "能碰：示例之旅、周末小旅行", or that it can reach no book yet. */
export function booksLine(conn: Pick<AiConnection, 'book_ids'>, books: BookListEntry[] | undefined): string {
  if (conn.book_ids.length === 0) return t.noBooks
  const titles = conn.book_ids.map((id) => books?.find((b) => b.id === id)?.title ?? t.unknownBook)
  return t.books(titles.join(t.bookSeparator))
}

/** What a connection may do now, for a version conflict: "只读 · 能碰：示例之旅". */
export function scopeLine(conn: AiConnection, books: BookListEntry[] | undefined): string {
  const parts = [t[conn.access], booksLine(conn, books)]
  if (conn.can_create_books) parts.push(t.canCreate)
  return parts.join(' · ')
}
