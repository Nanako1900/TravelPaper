import { useSettingsWrite } from '@/api/settings'
import type { BookListEntry } from '@/api/types'
import { Button, SectionHeading, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { addDays, formatMonthDay, timestampDate } from '@/lib/time'

const t = copy.home.deleted
const RESTORE_DAYS = 7

/** 最近删除: books deleted in the last 7 days, each with 恢复 (api.md DELETE /books/{id}/deletion). */
export function DeletedBooks({ books }: { books: BookListEntry[] }) {
  if (books.length === 0) return null
  return (
    <section aria-labelledby="deleted-h" className="flex flex-col gap-3 px-page pt-4">
      <SectionHeading id="deleted-h">{t.heading}</SectionHeading>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {books.map((b) => (
          <DeletedRow key={b.id} book={b} />
        ))}
      </ul>
    </section>
  )
}

function DeletedRow({ book }: { book: BookListEntry }) {
  const restore = useSettingsWrite(book.id)
  const toast = useUndoToast()
  const until = book.deleted_at
    ? formatMonthDay(addDays(timestampDate(book.deleted_at, book.timezone), RESTORE_DAYS))
    : ''
  return (
    <li className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
      <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
        <span className="text-body font-semibold">{book.title}</span>
        <span className="tabular text-label text-ink-3">{t.until(until)}</span>
      </div>
      <Button
        aria-label={t.restoreFor(book.title)}
        disabled={restore.isPending}
        onClick={() =>
          restore.mutate(
            { kind: 'restore-book', bookId: book.id },
            {
              onSuccess: () => toast.show({ message: t.restored }),
              onError: (err) => toast.show({ message: errorText(err) }),
            },
          )
        }
      >
        {t.restore}
      </Button>
    </li>
  )
}
