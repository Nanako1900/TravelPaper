import type { CompareChangeSet, CompareEntry, CompareSection } from '@/api/history.types'
import type { DaySummary } from '@/api/types'
import { DiffList, DiffRow } from '@/components/ui'
import { copy } from '@/copy'
import { history as historyCopy } from '@/copy/history'
import { actorLabel, entityWord, opTitle, type People } from '@/features/changes/describe'
import { cn } from '@/lib/cn'
import { formatMoney } from '@/lib/money'
import { formatDayLabel, formatTimestamp } from '@/lib/time'
import { displayKind, entryFields, entryKey, namedSection, reordered } from './compareView'

const t = historyCopy.compare

interface Props {
  sections: CompareSection[]
  /** The change sets the entries point at, for who and when (openapi Compare.change_sets). */
  changeSets: CompareChangeSet[]
  timeZone: string
  people: People
  days: DaySummary[]
  /** Restore one difference; undefined when restoring is not possible here. */
  onRestore?: (entry: CompareEntry) => void
  busy: boolean
}

/** The server's `label` is not shown: a day's date and title, or 预订 / 账本 / 页面. */
function sectionTitle(s: CompareSection, days: DaySummary[]): string {
  const named = namedSection(s)
  if (named) return t.sections[named]
  return t.sections.day(formatDayLabel(s.key), days.find((d) => d.date === s.key)?.title ?? null)
}

/** Each person's net change over the ledger's differences, summed from every entry's `balance_effects`. */
function sumEffects(entries: CompareEntry[]) {
  const sums = new Map<string, { amount: number; currency: string }>()
  for (const e of entries) {
    for (const b of e.balance_effects ?? []) {
      const cur = sums.get(b.member_id)
      sums.set(b.member_id, { amount: (cur?.amount ?? 0) + b.delta.amount, currency: b.delta.currency })
    }
  }
  return [...sums.entries()].map(([member_id, delta]) => ({ member_id, delta })).filter((x) => x.delta.amount !== 0)
}

function BalanceEffects({ section, people }: { section: CompareSection; people: People }) {
  const effects = sumEffects(section.entries)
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

/** "小禾的 AI · 12/29 11:40" from the entry's change set; who alone when the set is not listed; or that nobody can tell. */
function byLine(entry: CompareEntry, sets: ReadonlyMap<string, CompareChangeSet>, people: People, timeZone: string) {
  const cs = entry.change_set_id ? sets.get(entry.change_set_id) : undefined
  const actor = cs?.actor ?? entry.actor
  if (!actor) return t.unattributed
  const who = actorLabel(actor, people)
  return cs ? t.byAt(who, formatTimestamp(cs.created_at, timeZone)) : who
}

function Entry({
  entry,
  sets,
  timeZone,
  people,
  onRestore,
  busy,
}: { entry: CompareEntry; sets: ReadonlyMap<string, CompareChangeSet> } & Pick<
  Props,
  'people' | 'onRestore' | 'busy' | 'timeZone'
>) {
  const title = opTitle({ entity: entry.entity, title: entry.title, date: entry.date ?? null })
  return (
    <DiffRow
      kind={displayKind(entry)}
      title={title}
      context={entry.title ? entityWord(entry.entity) : undefined}
      fields={entryFields(entry, people)}
      by={byLine(entry, sets, people, timeZone)}
      viaAi={entry.actor?.via === 'mcp'}
      note={reordered(entry) && <span className="text-secondary text-ink-2">{t.reordered}</span>}
      onRestore={onRestore ? () => !busy && onRestore(entry) : undefined}
      restoreDisabled={busy}
      restoreLabel={t.restore}
    />
  )
}

/** The differences, by day and then 预订, 账本, 页面 (product design §10.4). */
export function CompareSections({ sections, changeSets, timeZone, people, days, onRestore, busy }: Props) {
  const sets = new Map(changeSets.map((cs) => [cs.id, cs]))
  return (
    <div className="flex flex-col gap-4">
      {sections.map((s) => (
        <section key={s.key} aria-label={sectionTitle(s, days)} className="flex flex-col gap-1">
          <h3 className="m-0 text-[15px] font-bold">{sectionTitle(s, days)}</h3>
          {s.key === 'ledger' && <BalanceEffects section={s} people={people} />}
          <DiffList>
            {s.entries.map((e) => (
              <Entry
                key={entryKey(e)}
                entry={e}
                sets={sets}
                timeZone={timeZone}
                people={people}
                onRestore={onRestore}
                busy={busy}
              />
            ))}
          </DiffList>
        </section>
      ))}
    </div>
  )
}
