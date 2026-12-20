import type { CompareChangeSet, CompareEntry } from '@/api/history.types'
import { Button, StatusTag } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import { actorLabel, type People } from '@/features/changes/describe'
import { formatTimestamp } from '@/lib/time'
import { groupBySet } from './compareView'

const t = historyCopy.compare.groups

interface Props {
  changeSets: CompareChangeSet[]
  entries: CompareEntry[]
  people: People
  timeZone: string
  onRestore?: (changeSetId: string, entries: CompareEntry[]) => void
  busy: boolean
}

/**
 * The change sets behind the differences on screen, from the comparison's
 * `change_sets` (openapi 0.7.0): who, when, the AI's note when there is one
 * to show, and how many of the differences each made. "恢复这一组改动"
 * restores by change set: the server puts back everything that group changed
 * and skips what was changed since (product design §10.5).
 */
export function ChangeSetGroups({ changeSets, entries, people, timeZone, onRestore, busy }: Props) {
  const groups = groupBySet(changeSets, entries)
  if (groups.length === 0) return null
  return (
    <section aria-labelledby="cmp-groups-h" className="flex flex-col gap-2">
      <h3 id="cmp-groups-h" className="m-0 text-[15px] font-bold">
        {t.heading}
      </h3>
      <p className="m-0 text-secondary text-ink-3">{t.body}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {groups.map((g) => {
          const who = actorLabel(g.actor, people)
          const when = formatTimestamp(g.createdAt, timeZone)
          return (
            <li
              key={g.changeSetId}
              aria-label={t.label(who, when)}
              className="flex flex-col gap-1.5 border-b border-divider px-4 py-3 last:border-b-0"
            >
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-label font-semibold text-ink-2">{who}</span>
                <span className="tabular text-label text-ink-3">{when}</span>
                <StatusTag tone="neutral" className="py-0.5">
                  {g.actor.via === 'mcp' ? t.viaAi(g.entries.length) : t.count(g.entries.length)}
                </StatusTag>
              </div>
              {g.summary && <p className="m-0 text-secondary text-ink-2">{t.summary(g.summary)}</p>}
              {onRestore && (
                <Button className="self-start" disabled={busy} onClick={() => onRestore(g.changeSetId, g.entries)}>
                  {t.restore}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
