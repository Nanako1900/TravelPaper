import { useRevertChangeSet } from '@/api/changes'
import { useUndoToast } from '@/components/ui'
import { revertMessage } from '@/features/changes/revertMessage'
import { errorText } from '@/lib/errors'

/**
 * `undo(changeSetId)` for an undo toast: reverts the change set and says how
 * it went. Call it in a component that outlives the sheet that wrote, or the
 * result toast is lost when the sheet closes.
 */
export function useUndo(bookId: string) {
  const toast = useUndoToast()
  const revert = useRevertChangeSet(bookId)
  return (changeSetId: string | null) =>
    changeSetId
      ? () =>
          // mutateAsync, not mutate: mutate's callbacks do not run once the page is left, the toast is still there.
          void revert.mutateAsync(changeSetId).then(
            (res) => toast.show({ message: revertMessage(res) }),
            (err: unknown) => toast.show({ message: errorText(err) }),
          )
      : undefined
}
