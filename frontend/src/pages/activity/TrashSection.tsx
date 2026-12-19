import { useRestoreFromTrash, useRevertChangeSet, useTrash, type TrashEntry } from '@/api/changes'
import { Button, ErrorState, SectionHeading, Skeleton, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { formatTimestamp } from '@/lib/time'
import { entityWord } from './describe'

const t = copy.activity.trash

function titleOf(entry: TrashEntry): string {
  const word = entityWord(entry.entity)
  const name = entry.value.title ?? entry.value.name
  return name ? `${word} · ${name}` : copy.activity.untitled(word)
}

/** 回收站: what was deleted in the last 30 days, each with 恢复 (architecture.md §4.6). */
export function TrashSection({ bookId, timeZone, readOnly }: { bookId: string; timeZone: string; readOnly: boolean }) {
  const trash = useTrash(bookId)
  const restore = useRestoreFromTrash(bookId)
  const revert = useRevertChangeSet(bookId)
  const toast = useUndoToast()

  const onRestore = (entry: TrashEntry) =>
    restore.mutate(entry, {
      onSuccess: ({ changeSetId }) =>
        toast.show({
          message: t.restored,
          onUndo: changeSetId
            ? () =>
                revert.mutate(changeSetId, {
                  onSuccess: () => toast.show({ message: copy.bookings.toast.undone }),
                  onError: (err) => toast.show({ message: errorText(err) }),
                })
            : undefined,
        }),
      onError: (err) => toast.show({ message: errorText(err) }),
    })

  const items = trash.data?.items ?? []
  return (
    <section aria-labelledby="trash-h" className="flex flex-col gap-3 px-page pt-8">
      <SectionHeading id="trash-h">{t.heading}</SectionHeading>
      <p className="m-0 text-secondary text-ink-3">{t.body}</p>
      {trash.isPending && <Skeleton className="h-16" />}
      {trash.isError && <ErrorState error={trash.error} onRetry={() => void trash.refetch()} />}
      {trash.data && items.length === 0 && <p className="m-0 text-secondary text-ink-2">{t.empty}</p>}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {items.map((entry) => {
            const title = titleOf(entry)
            return (
              <li
                key={`${entry.entity}:${entry.value.id}`}
                className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0"
              >
                <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
                  <span className="text-body font-semibold">{title}</span>
                  <span className="tabular text-label text-ink-3">
                    {t.deletedAt(formatTimestamp(entry.deleted_at, timeZone))}
                  </span>
                </div>
                {!readOnly && (
                  <Button
                    aria-label={t.restoreLabel(title)}
                    disabled={restore.isPending}
                    onClick={() => onRestore(entry)}
                  >
                    {t.restore}
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
