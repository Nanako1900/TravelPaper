import { useQueries } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import type { DayJournal } from '@/api/book.types'
import { attachmentQuery } from '@/api/attachments'
import { useBook } from '@/api/books'
import { dayQuery } from '@/api/days'
import { useDayJournals } from '@/api/journal'
import { usePages } from '@/api/pages'
import type { BookOverview, DayDetail } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, ButtonLink, EmptyState, ErrorState } from '@/components/ui'
import { copy } from '@/copy'
import { AuthImage } from '@/features/attachments'
import { readerBookFromApp, readerPhotoIds } from '@/features/book/fromApp'
import { ReaderImageContext } from '@/features/book/ReaderFigure'
import { ReaderSkeleton } from '@/features/book/ReaderSkeleton'
import { isEmptyBook } from '@/features/book/readerLogic'
import { ReadingView } from '@/features/book/ReadingView'
import { useBookId } from '@/layouts/useBookId'
import { formatMonthDay, timestampDate } from '@/lib/time'
import { ExportSheet } from './ExportSheet'

const r = copy.book.reader

function VersionLine({ overview }: { overview: BookOverview }) {
  const { book } = overview
  const base = book.baseline
  if (!base) return <p className="m-0 text-secondary text-ink-3">{r.versionLive}</p>
  return (
    <p className="m-0 text-secondary text-ink-2">
      {r.versionFinal(formatMonthDay(timestampDate(base.set_at, book.timezone)), base.changes_since)}{' '}
      {base.changes_since > 0 && (
        <Link to={routes.compare(book.id, { from: base.snapshot_id })} className="print:hidden">
          {r.versionCompare}
        </Link>
      )}
    </p>
  )
}

function Actions({ bookId, onExport }: { bookId: string; onExport: () => void }) {
  return (
    <div role="group" aria-label={r.actionsLabel} className="flex flex-wrap gap-2 print:hidden">
      <ButtonLink to={routes.shareSettings(bookId)}>{r.share}</ButtonLink>
      <Button onClick={onExport}>{r.exportLabel}</Button>
      <Button onClick={() => window.print()}>{r.print}</Button>
      <ButtonLink to={routes.bookPages(bookId)}>{r.managePages}</ButtonLink>
    </div>
  )
}

/** Everything the reader needs: the overview, each day, the pages, each day's journal. */
function useReaderData(bookId: string) {
  const overview = useBook(bookId)
  const dates = overview.data?.days.map((d) => d.date) ?? []
  const days = useQueries({ queries: dates.map((d) => dayQuery(bookId, d)) })
  const pages = usePages(bookId)
  const journals = useDayJournals(bookId, dates, overview.isSuccess)
  const photoIds = overview.data
    ? readerPhotoIds(
        overview.data,
        days.flatMap((q) => (q.data ? [q.data] : [])),
      )
    : []
  // A picture is decoration: one that cannot be read is left out, never an error.
  const photos = useQueries({ queries: photoIds.map((id) => ({ ...attachmentQuery(bookId, id), retry: false })) })
  const all = [overview, pages, ...days, ...journals]
  const error = all.find((q) => q.error)?.error ?? null
  const ready = all.every((q) => q.isSuccess)
  const retry = () => all.filter((q) => q.error).forEach((q) => void q.refetch())
  if (!ready || !overview.data || !pages.data) return { error, retry, data: null }
  const dayMap = new Map<string, DayDetail>()
  days.forEach((q) => q.data && dayMap.set(q.data.day.date, q.data))
  const journalMap = new Map<string, DayJournal>()
  journals.forEach((q) => q.data && journalMap.set(q.data.date, q.data))
  const book = readerBookFromApp({
    overview: overview.data,
    days: dayMap,
    pages: pages.data.items,
    journals: journalMap,
    photos: new Map(photos.flatMap((q) => (q.data ? [[q.data.id, q.data] as const] : []))),
  })
  return { error, retry, data: { overview: overview.data, book } }
}

/** 旅书 /b/:bookId/book — the trip as something you read (product design §7). */
export function ReaderPage() {
  const bookId = useBookId()
  const navigate = useNavigate()
  const [exporting, setExporting] = useState(false)
  const { error, retry, data } = useReaderData(bookId)
  const { hash } = useLocation()
  const ready = Boolean(data)
  // The book loads after the URL is set, so jump to "#day-…" once it is on the page.
  useEffect(() => {
    if (ready && hash) document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView?.()
  }, [ready, hash])

  if (error) {
    return (
      <div className="px-page pt-6">
        <ErrorState error={error} onRetry={retry} />
      </div>
    )
  }
  if (!data) return <ReaderSkeleton />

  const { overview, book } = data
  const renderImage = (url: string, alt: string) => (
    <AuthImage
      bookId={bookId}
      url={url}
      alt={alt}
      className="w-full rounded-control object-cover"
      skeletonClassName="h-48"
    />
  )
  const archived = overview.book.archived
  const me = overview.book.me
  const extra = (
    <div className="flex flex-col gap-3">
      <VersionLine overview={overview} />
      <Actions bookId={bookId} onExport={() => setExporting(true)} />
    </div>
  )
  const exportSheet = exporting && <ExportSheet bookId={bookId} onClose={() => setExporting(false)} />

  if (isEmptyBook(book)) {
    return (
      <div className="flex flex-col gap-6 px-page pt-6">
        <h1 className="m-0 font-serif text-display font-bold">{book.title}</h1>
        {extra}
        <EmptyState
          message={r.empty}
          onAskAi={() => void navigate(routes.connectAi())}
          onAdd={() => void navigate(routes.itinerary(bookId))}
        />
        {exportSheet}
      </div>
    )
  }

  return (
    <ReaderImageContext.Provider value={renderImage}>
      <ReadingView
        book={book}
        coverExtra={extra}
        dayEditLink={(d, n) =>
          archived ? null : (
            <ButtonLink
              to={routes.day(bookId, d.date)}
              variant="link"
              aria-label={r.editItinerary(n)}
              className="print:hidden"
            >
              {r.edit}
            </ButtonLink>
          )
        }
        journalAction={(d) =>
          archived ? null : (
            <ButtonLink to={routes.journal(bookId, d.date)} variant="link" className="print:hidden">
              {d.journals.some((j) => j.member_id === me) ? r.editJournal : r.writeJournal}
            </ButtonLink>
          )
        }
        pagesAction={
          <ButtonLink to={routes.bookPages(bookId)} variant="link" className="print:hidden">
            {r.editPages}
          </ButtonLink>
        }
      />
      {exportSheet}
    </ReaderImageContext.Provider>
  )
}
