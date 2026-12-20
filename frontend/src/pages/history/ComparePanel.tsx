import { useId } from 'react'
import { useCompare } from '@/api/history'
import type { SnapshotEntry } from '@/api/history.types'
import type { Book, DaySummary } from '@/api/types'
import { Button, EmptyState, ErrorState, Field, inputClass, Skeleton, Switch } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import type { People } from '@/features/changes/describe'
import { snapshotName, type NameContext } from '@/features/history/snapshotName'
import { formatDayLabel } from '@/lib/time'
import { ChangeSetGroups } from './ChangeSetGroups'
import { CompareSections } from './CompareSections'
import { allEntries, breakdown, defaultFrom, entryKey, entryTitle, preRestoreSnapshot } from './compareView'
import { RestoreOutcomeNote } from './RestoreOutcomeNote'
import type { CompareParams } from './useCompareParams'
import type { useHistoryActions } from './useHistoryActions'

const t = historyCopy.compare

interface Props {
  book: Book
  people: People
  names: NameContext
  days: DaySummary[]
  snapshots: SnapshotEntry[]
  params: CompareParams
  setParams: (next: Partial<CompareParams>) => void
  actions: ReturnType<typeof useHistoryActions>
}

function Pickers({
  snapshots,
  names,
  from,
  params,
  setParams,
}: Pick<Props, 'snapshots' | 'names' | 'params' | 'setParams'> & { from: string }) {
  // A 定稿 keeps the name of the version it was set from; say which is which.
  const label = (s: SnapshotEntry) =>
    s.kind === 'final' && s.name ? historyCopy.name.finalCopy(s.name) : snapshotName(s, names)
  return (
    <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2">
      <Field label={t.from}>
        {(f) => (
          <select {...f} className={inputClass} value={from} onChange={(e) => setParams({ from: e.target.value })}>
            {snapshots.map((s) => (
              <option key={s.id} value={s.id}>
                {label(s)}
              </option>
            ))}
          </select>
        )}
      </Field>
      <Field label={t.to}>
        {(f) => (
          <select {...f} className={inputClass} value={params.to} onChange={(e) => setParams({ to: e.target.value })}>
            <option value="now">{t.now}</option>
            {snapshots.map((s) => (
              <option key={s.id} value={s.id}>
                {label(s)}
              </option>
            ))}
          </select>
        )}
      </Field>
    </div>
  )
}

/** 对比: pick two versions (or one and now), filter to AI's, and restore one difference or a whole group. */
export function ComparePanel({ book, people, names, days, snapshots, params, setParams, actions }: Props) {
  const headingId = useId()
  const from = params.from ?? defaultFrom(snapshots)?.id ?? ''
  const compare = useCompare(book.id, { from, to: params.to, viaAiOnly: params.ai }, Boolean(from))
  const canRestore = params.to === 'now' && !book.archived
  const sections = (compare.data?.sections ?? []).filter((s) => !params.day || s.key === params.day)
  const entries = allEntries({ sections })
  const outcome = actions.outcome
  // Only a whole-version restore saves a snapshot first; find it by the restore's change set.
  const preSnapshot = outcome?.kind === 'version' ? preRestoreSnapshot(snapshots, outcome.changeSetId) : undefined
  const onScreen = new Map(entries.map((e) => [entryKey(e), entryTitle(e)]))

  return (
    <section id="compare" aria-labelledby={headingId} className="flex scroll-mt-4 flex-col gap-3 px-page pt-6">
      <h2 id={headingId} className="m-0 text-section font-bold">
        {t.heading}
      </h2>
      <Pickers snapshots={snapshots} names={names} from={from} params={params} setParams={setParams} />
      <Switch checked={params.ai} onChange={(ai) => setParams({ ai })} label={t.aiOnly} description={t.aiOnlyHint} />
      {params.day && (
        <div className="flex flex-wrap items-center gap-2 text-secondary">
          <span className="font-semibold">{t.oneDay(formatDayLabel(params.day))}</span>
          <Button variant="link" className="px-1" onClick={() => setParams({ day: undefined })}>
            {t.allDays}
          </Button>
        </div>
      )}
      {outcome && (
        <RestoreOutcomeNote
          outcome={outcome}
          onScreen={onScreen}
          preSnapshotName={preSnapshot ? snapshotName(preSnapshot, names) : null}
        />
      )}
      {compare.isPending && <Skeleton className="h-[220px]" />}
      {compare.isError && <ErrorState title={t.loadFailed} error={compare.error} onRetry={() => compare.refetch()} />}
      {compare.data && (
        <>
          <div className="flex flex-col gap-0.5">
            <p className="m-0 text-[16px] font-semibold">
              {t.summary(compare.data.summary.total, compare.data.summary.via_ai)}
            </p>
            {entries.length > 0 && <p className="m-0 text-secondary text-ink-2">{breakdown(entries)}</p>}
            {!canRestore && !book.archived && <p className="m-0 text-label text-ink-3">{t.restoreOnlyNow}</p>}
          </div>
          {entries.length === 0 && <EmptyState message={params.day ? t.dayEmpty : params.ai ? t.sameAi : t.same} />}
          <ChangeSetGroups
            changeSets={compare.data.change_sets}
            timeZone={book.timezone}
            entries={entries}
            people={people}
            onRestore={canRestore ? actions.restoreGroup : undefined}
            busy={actions.busy}
          />
          <CompareSections
            sections={sections}
            changeSets={compare.data.change_sets}
            timeZone={book.timezone}
            people={people}
            days={days}
            onRestore={canRestore ? (e) => actions.restoreOne(from, e) : undefined}
            busy={actions.busy}
          />
        </>
      )}
    </section>
  )
}
