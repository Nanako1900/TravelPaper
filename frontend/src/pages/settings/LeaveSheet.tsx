import { useSettlement } from '@/api/ledger'
import type { Book, Transfer } from '@/api/types'
import { copy } from '@/copy'
import { myOpenMarks } from '@/features/ledger/leftBook'
import { useOutboxItems } from '@/features/outbox/useOutboxItems'
import { ConfirmSheet, UnsettledNote } from './MemberSheets'
import { peopleMore } from '@/copy/peopleMore'

const t = copy.settings.members

interface Props {
  book: Book
  /** I am the last one with an account: leaving deletes the book (restorable by me for 7 days). */
  last: boolean
  busy: boolean
  onLeave: (marks: Transfer[]) => void
  onClose: () => void
}

/**
 * 退出这本书？ Warns about unsettled money, about what happens to the book
 * when I am the last one with an account, and about my 已转 still waiting to
 * be confirmed: those I can still take back from 我的旅书 right after leaving.
 */
export function LeaveSheet({ book, last, busy, onLeave, onClose }: Props) {
  const settlement = useSettlement(book.id)
  // When my leaving deletes the book there is nothing left to take back from (a deleted book is 404 too):
  // the book itself is restored instead.
  const marks = last ? [] : myOpenMarks(settlement.data, book.me)
  // Expenses kept on this phone to send later can no longer go in once I have left (every answer is 404).
  const unsent = useOutboxItems(book.id).items.length
  return (
    <ConfirmSheet
      title={t.leaveTitle}
      body={last ? peopleMore.members.leaveLastBody : t.leaveBody}
      confirm={t.leaveConfirm}
      busy={busy}
      onClose={onClose}
      onConfirm={() => onLeave(marks)}
    >
      <UnsettledNote book={book} />
      {unsent > 0 && (
        <p className="m-0 rounded-control bg-attention-soft p-3 text-secondary text-attention">
          {peopleMore.members.leaveUnsent(unsent)}
        </p>
      )}
      {marks.length > 0 && (
        <p className="m-0 rounded-control bg-attention-soft p-3 text-secondary text-attention">
          {peopleMore.members.leaveOpenMarks(marks.length)}
        </p>
      )}
    </ConfirmSheet>
  )
}
