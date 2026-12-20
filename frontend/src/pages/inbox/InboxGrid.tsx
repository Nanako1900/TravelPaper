import type { Attachment, Book } from '@/api/types'
import { copy } from '@/copy'
import { AttachmentTile } from '@/features/attachments'
import { formatTimestamp } from '@/lib/time'

/** My unfiled pictures, newest first, each with when it was added. */
export function InboxGrid({
  book,
  items,
  onOpen,
}: {
  book: Book
  items: Attachment[]
  onOpen: (a: Attachment) => void
}) {
  return (
    <ul className="m-0 grid list-none grid-cols-3 gap-x-2 gap-y-3 p-0 min-[420px]:grid-cols-4">
      {items.map((a) => {
        const when = formatTimestamp(a.created_at, book.timezone)
        return (
          <li key={a.id} className="flex min-w-0 flex-col gap-1">
            <AttachmentTile
              bookId={book.id}
              attachment={a}
              label={copy.inbox.item(a.filename, copy.attachments.addedAt(when))}
              onOpen={() => onOpen(a)}
            />
            <span className="text-label text-ink-3 tabular">{when}</span>
          </li>
        )
      })}
    </ul>
  )
}
