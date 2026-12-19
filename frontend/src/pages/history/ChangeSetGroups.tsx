import type { CompareChangeSet, CompareEntryView } from '@/api/history.types'
import { Button, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { actorLabel, type People } from '@/features/changes/describe'
import { formatTimestamp } from '@/lib/time'
import { entriesBySet } from './compareView'

const t = copy.history.compare.groups

interface Props {
  sets: CompareChangeSet[]
  entries: CompareEntryView[]
  people: People
  timeZone: string
  onRestore?: (entries: CompareEntryView[]) => void
  busy: boolean
}

/**
 * The change sets behind the differences on screen. An AI's own sentence is
 * shown as written and marked 经 AI; "恢复这一组" puts back what that group
 * changed (product design §10.5).
 */
export function ChangeSetGroups({ sets, entries, people, timeZone, onRestore, busy }: Props) {
  const bySet = entriesBySet(entries)
  const shown = sets.filter((s) => (bySet.get(s.id)?.length ?? 0) > 0)
  if (shown.length === 0) return null
  return (
    <section aria-labelledby="cmp-groups-h" className="flex flex-col gap-2">
      <h3 id="cmp-groups-h" className="m-0 text-[15px] font-bold">
        {t.heading}
      </h3>
      <p className="m-0 text-secondary text-ink-3">{t.body}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {shown.map((s) => {
          const mine = bySet.get(s.id) ?? []
          const ai = s.actor.via === 'mcp'
          return (
            <li key={s.id} className="flex flex-col gap-1.5 border-b border-divider px-4 py-3 last:border-b-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-label font-semibold text-ink-2">
                  {actorLabel(s.actor, people)} · {formatTimestamp(s.created_at, timeZone)}
                </span>
                <StatusTag tone="neutral" className="py-0.5">
                  {ai ? t.viaAi(mine.length) : t.count(mine.length)}
                </StatusTag>
              </div>
              {ai && s.summary && <p className="m-0 text-body">{s.summary}</p>}
              {onRestore && (
                <Button className="self-start" disabled={busy} onClick={() => onRestore(mine)}>
                  {t.restore(mine.length)}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
