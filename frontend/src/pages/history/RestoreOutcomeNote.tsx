import type { RestoreSkipped } from '@/api/history.types'
import { history as historyCopy } from '@/copy/history'
import { opTitle } from '@/features/changes/describe'
import { entryKey, skippedLine } from './compareView'
import type { RestoreOutcome } from './useHistoryActions'

const t = historyCopy.outcome

interface Props {
  outcome: RestoreOutcome
  /** Titles of the differences on screen now, by `entryKey`. */
  onScreen: ReadonlyMap<string, string>
  /** The snapshot a whole-version restore saved first, worded; null when there is none. */
  preSnapshotName: string | null
}

/** What the last restore did, and what it skipped and why (product design §10.5). */
export function RestoreOutcomeNote({ outcome, onScreen, preSnapshotName }: Props) {
  const skipped = outcome.skipped
  const titleOf = (s: RestoreSkipped) => {
    const key = entryKey(s)
    return outcome.titles.get(key) ?? onScreen.get(key) ?? opTitle({ entity: s.entity, title: null, date: s.date })
  }
  return (
    <div
      role="status"
      className="flex flex-col gap-1 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention"
    >
      <p className="m-0">
        {t.restored(outcome.restored)}
        {skipped.length > 0 && (
          <>
            {t.skipped(skipped.length)}
            {skippedLine(skipped, titleOf)}
          </>
        )}
      </p>
      {preSnapshotName && <p className="m-0">{t.saved(preSnapshotName)}</p>}
    </div>
  )
}
