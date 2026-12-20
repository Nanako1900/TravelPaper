import type { SnapshotEntry } from '@/api/history.types'
import { Button, EmptyState, StatusTag } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import { personName, snapshotName, type NameContext } from '@/features/history/snapshotName'
import { formatTimestamp } from '@/lib/time'
import { pastFinal } from './compareView'

const t = historyCopy.versions

interface Props {
  snapshots: SnapshotEntry[]
  names: NameContext
  readOnly: boolean
  busy: boolean
  onCompare: (s: SnapshotEntry) => void
  onSetFinal: (s: SnapshotEntry) => void
  onRestore: (s: SnapshotEntry) => void
}

function Tags({ s }: { s: SnapshotEntry }) {
  return (
    <>
      {s.is_current_final && <StatusTag tone="accent">{t.current}</StatusTag>}
      {pastFinal(s) && <StatusTag tone="neutral">{t.pastFinal}</StatusTag>}
      {s.kind.startsWith('auto_') && <StatusTag tone="neutral">{t.auto}</StatusTag>}
    </>
  )
}

/** 各版: automatic and named versions, who and when, which one is the 定稿, and what can be done with each. */
export function VersionList({ snapshots, names, readOnly, busy, onCompare, onSetFinal, onRestore }: Props) {
  return (
    <section aria-labelledby="versions-h" className="flex flex-col gap-3 px-page pt-8">
      <h2 id="versions-h" className="m-0 text-section font-bold">
        {t.heading}
      </h2>
      {snapshots.length === 0 && <EmptyState message={t.empty} />}
      {snapshots.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {snapshots.map((s) => {
            const name = snapshotName(s, names)
            const when = formatTimestamp(s.created_at, names.timeZone)
            return (
              <li
                key={s.id}
                aria-label={name}
                className="flex flex-col gap-1.5 border-b border-divider px-4 py-3 last:border-b-0"
              >
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-body font-semibold">{name}</span>
                  <Tags s={s} />
                </div>
                <p className="tabular m-0 text-secondary text-ink-3">
                  {s.created_by_member_id ? t.by(personName(s.created_by_member_id, names), when) : t.at(when)}
                  {' · '}
                  {t.diff(s.diff_to_now)}
                </p>
                <div className="flex flex-wrap gap-2">
                  {s.diff_to_now > 0 && <Button onClick={() => onCompare(s)}>{t.compare}</Button>}
                  {!readOnly && !s.is_current_final && (
                    <Button disabled={busy} onClick={() => onSetFinal(s)}>
                      {t.setFinal}
                    </Button>
                  )}
                  {!readOnly && s.diff_to_now > 0 && (
                    <Button variant="link" className="px-2" disabled={busy} onClick={() => onRestore(s)}>
                      {t.restore}
                    </Button>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
