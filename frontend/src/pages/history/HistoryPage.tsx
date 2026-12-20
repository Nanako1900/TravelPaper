import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useLocation } from 'react-router'
import { useBook, useNamedMembers } from '@/api/books'
import { useCompare, useSnapshots } from '@/api/history'
import type { SnapshotEntry } from '@/api/history.types'
import { keys } from '@/api/keys'
import type { BookOverview } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, ErrorState, LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'
import type { People } from '@/features/changes/describe'
import { snapshotName, type NameContext } from '@/features/history/snapshotName'
import { useBookId } from '@/layouts/useBookId'
import { firstLoad } from '@/lib/firstLoad'
import { BaselineBanner } from './BaselineBanner'
import { ComparePanel } from './ComparePanel'
import { defaultFrom } from './compareView'
import { RestoreVersionSheet } from './RestoreVersionSheet'
import { SaveVersionSheet } from './SaveVersionSheet'
import { useCompareParams } from './useCompareParams'
import { useHistoryActions } from './useHistoryActions'
import { VersionList } from './VersionList'

const t = historyCopy

/** The real header and intro at once; the 定稿 banner and the comparison as blocks. */
function HistorySkeleton({ bookId }: { bookId: string }) {
  return (
    <div className="flex flex-col pb-10">
      <PageHeader
        title={t.title}
        backTo={routes.today(bookId)}
        action={<Skeleton className="h-target w-[68px] rounded-pill" />}
      />
      <p className="m-0 px-page pt-2 text-secondary text-ink-3">{t.intro}</p>
      <LoadingRegion>
        <div className="flex flex-col gap-4 px-page pt-4">
          <Skeleton className="h-[120px] rounded-card" />
          <Skeleton className="h-6 w-16" />
          <Skeleton className="h-[220px] rounded-card" />
        </div>
      </LoadingRegion>
    </div>
  )
}

/** /b/:bookId/history 历史 (product design §10, ui.md §1). */
export function HistoryPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const snapshots = useSnapshots(bookId)
  if (overview.isPending || snapshots.isPending) return <HistorySkeleton bookId={bookId} />
  if (overview.isError || snapshots.isError) {
    return (
      <div className="flex flex-col gap-4">
        <PageHeader title={t.title} backTo={routes.today(bookId)} />
        <div className="px-page">
          <ErrorState
            error={overview.error ?? snapshots.error}
            onRetry={() => Promise.all([overview.refetch(), snapshots.refetch()])}
          />
        </div>
      </div>
    )
  }
  return <HistoryView overview={overview.data} snapshots={snapshots.data.items} />
}

/** Follow a `#compare` link (from 动态 or the itinerary) to the comparison. */
function useScrollToCompare() {
  const { hash } = useLocation()
  useEffect(() => {
    if (hash === '#compare') document.getElementById('compare')?.scrollIntoView?.({ block: 'start' })
  }, [hash])
}

function HistoryView({ overview, snapshots }: { overview: BookOverview; snapshots: SnapshotEntry[] }) {
  const { book, days } = overview
  const members = useNamedMembers(book.id, overview.members)
  const [params, setParams] = useCompareParams()
  const actions = useHistoryActions(book.id)
  const [sheet, setSheet] = useState<{ kind: 'save' } | { kind: 'restore'; snapshot: SnapshotEntry } | null>(null)
  const readOnly = book.archived
  // The first comparison is waited for with the page: arriving later, it would push 各版 down the
  // screen. Once any comparison is here, the panel shows its own loading state for each new choice.
  const client = useQueryClient()
  const from = params.from ?? defaultFrom(snapshots)?.id ?? ''
  const compare = useCompare(book.id, { from, to: params.to, viaAiOnly: params.ai }, snapshots.length > 0)
  const anyCompared = client.getQueriesData({ queryKey: [...keys.book(book.id), 'compare'] }).some(([, d]) => d)
  const firstCompareLoading = snapshots.length > 0 && Boolean(from) && firstLoad(compare) && !anyCompared
  const people: People = { me: book.me, members, book }
  const names: NameContext = { me: book.me, members, timeZone: book.timezone }
  const close = () => setSheet(null)
  useScrollToCompare()

  const showCompare = (next: Parameters<typeof setParams>[0]) => {
    setParams(next)
    document.getElementById('compare')?.scrollIntoView?.({ block: 'start' })
  }

  return (
    <div className="flex flex-col pb-10">
      <PageHeader
        title={t.title}
        backTo={routes.today(book.id)}
        action={
          !readOnly && (
            <Button pill onClick={() => setSheet({ kind: 'save' })}>
              {t.save}
            </Button>
          )
        }
      />
      <p className="m-0 px-page pt-2 text-secondary text-ink-3">{t.intro}</p>
      <div className="px-page pt-4">
        <BaselineBanner
          book={book}
          names={names}
          onView={(ai) => showCompare({ from: book.baseline?.snapshot_id, to: 'now', ai, day: undefined })}
        />
      </div>
      {firstCompareLoading ? (
        <LoadingRegion>
          <div className="flex flex-col gap-4 px-page pt-6">
            <Skeleton className="h-6 w-16" />
            <Skeleton className="h-[420px] rounded-card" />
          </div>
        </LoadingRegion>
      ) : (
        <>
          {snapshots.length > 0 && (
            <ComparePanel
              book={book}
              people={people}
              names={names}
              days={days}
              snapshots={snapshots}
              params={params}
              setParams={setParams}
              actions={actions}
            />
          )}
          <VersionList
            snapshots={snapshots}
            names={names}
            readOnly={readOnly}
            busy={actions.busy}
            onCompare={(s) => showCompare({ from: s.id, to: 'now', day: undefined })}
            onSetFinal={(s) =>
              actions.setFinal(
                s,
                snapshotName(s, names),
                snapshots.find((x) => x.is_current_final),
              )
            }
            onRestore={(s) => setSheet({ kind: 'restore', snapshot: s })}
          />
        </>
      )}
      {sheet?.kind === 'save' && (
        <SaveVersionSheet
          busy={actions.busy}
          onSave={(name, final) => actions.save(name, final, close)}
          onClose={close}
        />
      )}
      {sheet?.kind === 'restore' && (
        <RestoreVersionSheet
          name={snapshotName(sheet.snapshot, names)}
          busy={actions.busy}
          onRestore={(scopes) =>
            actions.restoreVersion(sheet.snapshot.id, scopes, () => {
              close()
              setParams({ from: sheet.snapshot.id, to: 'now', day: undefined })
            })
          }
          onClose={close}
        />
      )}
    </div>
  )
}
