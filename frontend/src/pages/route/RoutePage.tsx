import { Fragment, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { useBookings } from '@/api/bookings'
import { useBook, useNamedMembers } from '@/api/books'
import { useItineraryDay } from '@/api/days'
import type { Book, BookOverview, Booking, Item } from '@/api/types'
import { routes } from '@/app/paths'
import { BottomSheet, EmptyState, ErrorState, PageHeader } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { dayRouteUrl } from '@/lib/maps'
import { formatDayLabel } from '@/lib/time'
import { ItinerarySkeleton } from '@/features/itinerary/ItinerarySkeleton'
import { LegEditor } from './LegEditor'
import { LegGap } from './LegGap'
import { RouteStop } from './RouteStop'
import { buildRoute, dayPlaces, gapMapsUrl, type Gap } from './routeSequence'
import { useLegActions } from './useLegActions'

const t = copy.route

/** /b/:bookId/days/:date/route 这一天怎么走 (product design §5.4–§5.6). */
export function RoutePage() {
  const bookId = useBookId()
  const { date = '' } = useParams<{ date: string }>()
  const overview = useBook(bookId)

  if (overview.isPending) {
    return (
      <>
        <PageHeader backTo={routes.day(bookId, date)} eyebrow={t.title} title={formatDayLabel(date)} />
        <ItinerarySkeleton withStrip={false} />
      </>
    )
  }
  if (overview.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={overview.error} onRetry={() => overview.refetch()} />
      </div>
    )
  }
  if (!overview.data.days.some((d) => d.date === date)) return <Navigate to={routes.itinerary(bookId)} replace />
  return <RouteDay key={date} overview={overview.data} date={date} />
}

function findBooking(bookings: Booking[], item: Item): Booking | undefined {
  return bookings.find((b) => b.id === item.booking_id || b.item_id === item.id)
}

function RouteDay({ overview, date }: { overview: BookOverview; date: string }) {
  const { book, days } = overview
  const members = useNamedMembers(book.id, overview.members)
  const day = useItineraryDay(book.id, date)
  const bookings = useBookings(book.id)
  const [editingKey, setEditingKey] = useState<string | null>(null)
  const actions = useLegActions(book.id, () => setEditingKey(null))
  const readOnly = book.archived

  const index = days.findIndex((d) => d.date === date)
  const morningStay = index > 0 ? (days[index - 1]?.stay_title ?? null) : null
  const summary = days[index]

  const header = <PageHeader backTo={routes.day(book.id, date)} eyebrow={t.title} title={formatDayLabel(date)} />
  if (day.isPending) {
    return (
      <>
        {header}
        <ItinerarySkeleton withStrip={false} />
      </>
    )
  }
  if (day.isError) {
    return (
      <>
        {header}
        <div className="px-page pt-4">
          <ErrorState error={day.error} onRetry={() => day.refetch()} />
        </div>
      </>
    )
  }

  const { items, legs } = day.data
  const nightStay = day.data.day.stay_title
  const layout = buildRoute(items, legs, { morning: morningStay, night: nightStay })
  const stayPlace = {
    morning: morningStay ? { name: morningStay, address: null } : null,
    night: nightStay ? { name: nightStay, address: null } : null,
  }
  // Looked up fresh each render, so the editor always holds the latest version of the leg.
  const gaps = [layout.start, ...layout.between, layout.end].filter((g): g is Gap => g !== null)
  const editing = gaps.find((g) => g.key === editingKey) ?? null
  const wholeDay = dayRouteUrl(dayPlaces(items))
  const name = (item: Item | null, stay: string | null) => item?.title ?? t.stayName(stay)
  const gapView = (gap: Gap) => (
    <LegGap
      key={gap.key}
      gap={gap}
      book={book}
      label={t.legBetween(name(gap.from, morningStay), name(gap.to, nightStay))}
      mapsUrl={gapMapsUrl(gap, stayPlace)}
      readOnly={readOnly}
      onEdit={() => {
        actions.clearConflict()
        setEditingKey(gap.key)
      }}
    />
  )

  return (
    <>
      {header}
      <div className="flex flex-col gap-1 px-page pt-1">
        <p className="m-0 text-secondary text-ink-2">{t.subtitle(summary?.city ?? null, nightStay)}</p>
        {wholeDay && (
          <>
            <a
              href={wholeDay}
              target="_blank"
              rel="noopener noreferrer"
              className="flex min-h-target items-center text-[14px] font-medium"
            >
              {t.wholeDay}
            </a>
            <p className="m-0 text-label text-ink-3">{t.wholeDayHint}</p>
          </>
        )}
      </div>
      <div className="flex flex-col px-page pt-4">
        {items.length === 0 ? (
          <EmptyState message={t.empty} />
        ) : (
          <>
            {layout.start && (
              <>
                <p className="m-0 text-label text-ink-3">{t.stayStart}</p>
                {gapView(layout.start)}
              </>
            )}
            {items.map((item, i) => (
              <Fragment key={item.id}>
                {i > 0 && layout.between[i - 1] && gapView(layout.between[i - 1] as Gap)}
                <RouteStop
                  book={book}
                  item={item}
                  booking={bookings.data ? findBooking(bookings.data.items, item) : bookings.isError ? undefined : null}
                  members={members}
                  readOnly={readOnly}
                />
              </Fragment>
            ))}
            {layout.end && (
              <>
                {gapView(layout.end)}
                <p className="m-0 text-label text-ink-3">{t.stayEnd}</p>
              </>
            )}
          </>
        )}
        <p className="m-0 pt-4 text-secondary text-ink-3">{t.hint}</p>
      </div>
      <LegSheet
        book={book}
        members={members}
        date={date}
        gap={editing}
        actions={actions}
        onClose={() => setEditingKey(null)}
      />
    </>
  )
}

function LegSheet({
  book,
  members,
  date,
  gap,
  actions,
  onClose,
}: {
  book: Book
  members: BookOverview['members']
  date: string
  gap: Gap | null
  actions: ReturnType<typeof useLegActions>
  onClose: () => void
}) {
  return (
    <BottomSheet open={gap !== null} onClose={onClose} title={t.legEditor.title}>
      {gap && (
        <LegEditor
          key={gap.key}
          actions={actions}
          gap={gap}
          date={date}
          currency={book.local_currency}
          me={book.me}
          members={members}
        />
      )}
    </BottomSheet>
  )
}
