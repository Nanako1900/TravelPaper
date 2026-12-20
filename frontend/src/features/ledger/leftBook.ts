import type { Book, Id, Member, Settlement, Transfer } from '@/api/types'

/**
 * After I leave a book I can no longer read it (every request answers 404),
 * with one exception (openapi cancelTransfer, 0.7.0): a 已转 I marked as the
 * payer that nobody has confirmed yet, I may still take back on the web, by
 * its id and current version. The page that leaves remembers those marks and
 * hands them to 我的旅书 in the navigation state, where they can be taken back.
 */
export interface LeftBook {
  bookId: Id
  title: string
  /** The settle currency and the local one, for showing amounts. */
  settle_currency: string
  local_currency: string
  /** My names for the people in it, as they were when I left. */
  names: Record<Id, string>
  marks: Transfer[]
}

/** My own marks still in flight: I am the payer and the one who marked it (`updated_by_member_id`). */
export function myOpenMarks(settlement: Settlement | undefined, me: Id): Transfer[] {
  return (settlement?.transfers ?? []).filter(
    (x) => x.status === 'sent' && x.id !== null && x.from_member_id === me && x.updated_by_member_id === me,
  )
}

/** The navigation state for 我的旅书 after leaving; nothing when there is nothing to take back. */
export function leftBookState(
  book: Book,
  members: readonly Member[],
  marks: Transfer[],
): { leftBook: LeftBook } | undefined {
  if (marks.length === 0) return undefined
  const names = Object.fromEntries(members.map((m) => [m.id, m.name]))
  return {
    leftBook: {
      bookId: book.id,
      title: book.title,
      settle_currency: book.settle_currency,
      local_currency: book.local_currency,
      names,
      marks,
    },
  }
}

/** The marks handed over by leaving, if this navigation carries any. */
export function readLeftBook(state: unknown): LeftBook | null {
  if (!state || typeof state !== 'object' || !('leftBook' in state)) return null
  const left = (state as { leftBook: unknown }).leftBook
  if (!left || typeof left !== 'object' || !Array.isArray((left as LeftBook).marks)) return null
  return left as LeftBook
}
