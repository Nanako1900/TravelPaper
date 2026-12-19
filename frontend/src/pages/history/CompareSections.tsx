import type { CompareEntryView, CompareSectionView } from '@/api/history.types'
import type { DaySummary } from '@/api/types'
import { DiffList, DiffRow } from '@/components/ui'
import { copy } from '@/copy'
import { actorLabel, entityWord, opTitle, type People } from '@/features/changes/describe'
import { cn } from '@/lib/cn'
import { formatMoney } from '@/lib/money'
import { formatDayLabel } from '@/lib/time'
import { entryFields, reordered } from './compareView'

const t = copy.history.compare

interface Props {
  sections: CompareSectionView[]
  people: People
  days: DaySummary[]
  /** Restore one difference; undefined when restoring is not possible here. */
  onRestore?: (entry: CompareEntryView) => void
  busy: boolean
}

function sectionTitle(s: CompareSectionView, days: DaySummary[]): string {
  if (s.kind !== 'day') return t.sections[s.kind]
  return t.sections.day(formatDayLabel(s.key), days.find((d) => d.date === s.key)?.title ?? null)
}

function BalanceEffects({ section, people }: { section: CompareSectionView; people: People }) {
  const effects = section.balance_effects ?? []
  if (effects.length === 0) return null
  const name = (id: string) =>
    id === people.me
      ? copy.activity.who.you
      : (people.members.find((m) => m.id === id)?.name ?? copy.activity.who.unknown)
  return (
    <div className="flex flex-col gap-0.5 rounded-control bg-muted px-3 py-2.5">
      <p className="m-0 text-label font-semibold text-ink-2">{t.balance.heading}</p>
      {effects.map((e) => {
        const amount = formatMoney({ ...e.delta, amount: Math.abs(e.delta.amount) }, people.book)
        return (
          <p
            key={e.member_id}
            className={cn('tabular m-0 text-secondary', e.delta.amount > 0 ? 'text-accent' : 'text-payable')}
          >
            {e.delta.amount > 0 ? t.balance.more(name(e.member_id), amount) : t.balance.less(name(e.member_id), amount)}
          </p>
        )
      })}
    </div>
  )
}

function Entry({
  entry,
  people,
  onRestore,
  busy,
}: { entry: CompareEntryView } & Pick<Props, 'people' | 'onRestore' | 'busy'>) {
  const title = opTitle(entry)
  return (
    <DiffRow
      kind={entry.kind}
      title={title}
      context={entry.title ? entityWord(entry.entity) : undefined}
      fields={entryFields(entry, people)}
      by={entry.actor ? actorLabel(entry.actor, people) : undefined}
      viaAi={entry.actor?.via === 'mcp'}
      note={reordered(entry) && <span className="text-secondary text-ink-2">{t.reordered}</span>}
      onRestore={onRestore ? () => !busy && onRestore(entry) : undefined}
      restoreLabel={t.restore}
    />
  )
}

/** The differences, by day and then 预订, 账本, 页面 (product design §10.4). */
export function CompareSections({ sections, people, days, onRestore, busy }: Props) {
  return (
    <div className="flex flex-col gap-4">
      {sections.map((s) => (
        <section key={s.key} aria-label={sectionTitle(s, days)} className="flex flex-col gap-1">
          <h3 className="m-0 text-[15px] font-bold">{sectionTitle(s, days)}</h3>
          {s.kind === 'ledger' && <BalanceEffects section={s} people={people} />}
          <DiffList>
            {s.entries.map((e) => (
              <Entry key={e.id} entry={e} people={people} onRestore={onRestore} busy={busy} />
            ))}
          </DiffList>
        </section>
      ))}
    </div>
  )
}
