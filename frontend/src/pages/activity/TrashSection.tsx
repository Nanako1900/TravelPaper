import { useRestoreFromTrash, useRevertChangeSet, useTrash } from '@/api/changes'
import type { TrashEntry } from '@/api/types'
import { Button, ErrorState, SectionHeading, Skeleton, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { revertMessage } from '@/features/changes/revertMessage'
import { errorText } from '@/lib/errors'
import { formatMonthDay, formatTimestamp, timestampDate } from '@/lib/time'
import { actorLabel, entityWord, type People } from '@/features/changes/describe'

const t = copy.activity.trash

function titleOf(entry: TrashEntry): string {
  const word = entityWord(entry.entity)
  return entry.title ? `${word} · ${entry.title}` : copy.activity.untitled(word)
}

/** "小禾删于 12/18 22:30 · 1/17 前可以恢复" */
function whenLine(entry: TrashEntry, timeZone: string, people: People): string {
  const who = actorLabel(
    { member_id: entry.deleted_by_member_id ?? '', via: 'web', ai_connection_id: null, client_name: null },
    people,
  )
  const until = formatMonthDay(timestampDate(entry.expires_at, timeZone))
  return `${t.deletedBy(who, formatTimestamp(entry.deleted_at, timeZone))} · ${t.restorableUntil(until)}`
}

/** 回收站: what was deleted in the last 30 days, each with 恢复 (architecture.md §4.6). */
interface TrashSectionProps {
  bookId: string
  timeZone: string
  people: People
  readOnly: boolean
}

export function TrashSection({ bookId, timeZone, people, readOnly }: TrashSectionProps) {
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
                  onSuccess: (res) => toast.show({ message: revertMessage(res) }),
                  onError: (err) => toast.show({ message: errorText(err) }),
                })
            : undefined,
        }),
      onError: (err) => {
        toast.show({ message: errorText(err) })
        // The list may be stale (restored or deleted again elsewhere): show what is there now.
        void trash.refetch()
      },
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
              <li key={entry.id} className="flex items-center gap-3 border-b border-divider px-4 py-3 last:border-b-0">
                <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
                  <span className="text-body font-semibold">{title}</span>
                  <span className="tabular text-label text-ink-3">{whenLine(entry, timeZone, people)}</span>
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
