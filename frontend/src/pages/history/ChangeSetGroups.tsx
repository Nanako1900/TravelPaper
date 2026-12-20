import type { CompareEntry } from '@/api/history.types'
import { Button, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { actorLabel, type People } from '@/features/changes/describe'
import { groupBySet } from './compareView'

const t = copy.history.compare.groups

interface Props {
  entries: CompareEntry[]
  people: People
  onRestore?: (changeSetId: string, entries: CompareEntry[]) => void
  busy: boolean
}

/**
 * The change sets behind the differences on screen, grouped from each
 * difference's `change_set_id` and `actor` (the comparison carries no list of
 * sets). "恢复这一组改动" restores by change set: the server puts back
 * everything that group changed and skips what was changed since
 * (product design §10.5).
 */
export function ChangeSetGroups({ entries, people, onRestore, busy }: Props) {
  const groups = groupBySet(entries)
  if (groups.length === 0) return null
  return (
    <section aria-labelledby="cmp-groups-h" className="flex flex-col gap-2">
      <h3 id="cmp-groups-h" className="m-0 text-[15px] font-bold">
        {t.heading}
      </h3>
      <p className="m-0 text-secondary text-ink-3">{t.body}</p>
      <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
        {groups.map((g) => {
          const ai = g.actor?.via === 'mcp'
          return (
            <li key={g.changeSetId} className="flex flex-col gap-1.5 border-b border-divider px-4 py-3 last:border-b-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-label font-semibold text-ink-2">
                  {g.actor ? actorLabel(g.actor, people) : copy.activity.who.unknown}
                </span>
                <StatusTag tone="neutral" className="py-0.5">
                  {ai ? t.viaAi(g.entries.length) : t.count(g.entries.length)}
                </StatusTag>
              </div>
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
