import type { RestoreDone } from '@/api/history'
import { copy } from '@/copy'
import { opTitle } from '@/features/changes/describe'
import { skippedLine } from './compareView'

const t = copy.history.outcome

/** What the last restore did, and what it skipped and why (product design §10.5). */
export function RestoreOutcomeNote({
  outcome,
  preSnapshotName,
}: {
  outcome: RestoreDone
  preSnapshotName: string | null
}) {
  const restored = outcome.results.filter((r) => r.outcome === 'restored').length
  const skipped = outcome.results.length - restored
  const untitled = (entity: string) => opTitle({ entity, title: null })
  return (
    <div
      role="status"
      className="flex flex-col gap-1 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention"
    >
      <p className="m-0">
        {t.restored(restored)}
        {skipped > 0 && (
          <>
            {t.skipped(skipped)}
            {skippedLine(outcome.results, untitled)}
          </>
        )}
      </p>
      {preSnapshotName && <p className="m-0">{t.saved(preSnapshotName)}</p>}
    </div>
  )
}
