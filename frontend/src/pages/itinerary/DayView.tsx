import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useBookings } from '@/api/bookings'
import { useItineraryDay } from '@/api/days'
import type { Book, DaySummary, Item, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { BottomSheet, Card, EmptyState, ErrorState, LoadingRegion } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { formatDayLabel } from '@/lib/time'
import { AskAiSheet } from './AskAiSheet'
import { DayEditor } from './DayEditor'
import { DayHeader } from './DayHeader'
import { DayTimeline } from './DayTimeline'
import { ItemEditor, type ItemEditorProps } from './ItemEditor'
import { ItinerarySkeleton, TimelineSkeleton } from '@/features/itinerary/ItinerarySkeleton'
import { useItemActions } from './useItemActions'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'

const t = copy.itinerary

interface Props {
  book: Book
  members: Member[]
  dates: string[]
  date: string
  /** The day from the overview: its head is drawn from it while the items load. */
  summary?: DaySummary
  wide: boolean
}

/** One day: head, timeline, and the item editor (sheet or right column). Selection lives in `?item=`. */
export function DayView({ book, members, dates, date, summary, wide }: Props) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const day = useItineraryDay(book.id, date)
  const bookings = useBookings(book.id)
  const [dayEditorOpen, setDayEditorOpen] = useState(false)
  const [askAiOpen, setAskAiOpen] = useState(false)
  const expenseSheet = useExpenseSheet(book, members)
  const readOnly = book.archived

  const select = (id: string | null) => {
    actions.clearConflict()
    setParams(id ? { item: id } : {}, { replace: true })
  }
  const actions = useItemActions(book.id, {
    onSaved: (item: Item, created: boolean) => {
      if (!wide) select(null)
      else if (created) select(item.id)
    },
    onGone: () => select(null),
  })
  const selectedParam = params.get('item')

  if (day.isPending) {
    // The strip and the day's head are known already: only the timeline waits.
    if (!summary) return <ItinerarySkeleton />
    // The same tree as below up to the head, so the date strip stays mounted when the items arrive.
    return (
      <>
        <div className={cn(wide && 'grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] items-start gap-6')}>
          <div className="flex min-w-0 flex-col">
            <DayHeader
              book={book}
              dates={dates}
              day={summary}
              readOnly={readOnly}
              onSelectDate={(d) => navigate(routes.day(book.id, d))}
              onEditDay={() => undefined}
            />
            <LoadingRegion>
              <TimelineSkeleton />
            </LoadingRegion>
          </div>
        </div>
      </>
    )
  }
  if (day.isError) {
    return (
      <div className="px-page pt-4">
        <ErrorState error={day.error} onRetry={() => day.refetch()} />
      </div>
    )
  }

  const { items, checks } = day.data
  const creating = selectedParam === 'new' && !readOnly
  const selected = items.find((i) => i.id === selectedParam) ?? null
  const editorOpen = creating || selected !== null
  const dayLabel = formatDayLabel(date)

  const editorProps: ItemEditorProps = {
    actions,
    me: book.me,
    members,
    readOnly,
    item: creating ? null : selected,
    date,
    dayItems: items,
    dates,
    onRecordExpense: (item: Item) => {
      if (!wide) select(null)
      expenseSheet.open({
        kind: 'create',
        prefill: {
          description: item.title,
          participants: item.participant_ids,
          category: item.type,
          item_id: item.id,
          booking_id: item.booking_id,
        },
      })
    },
  }
  const editorTitle = creating ? t.editor.newTitle : t.editor.editTitle
  const editor = editorOpen && <ItemEditor key={creating ? 'new' : selected?.id} {...editorProps} />

  const timeline = (
    <div className="flex flex-col gap-3 px-page pt-3">
      {items.length === 0 ? (
        <EmptyState
          message={t.empty}
          onAskAi={readOnly ? undefined : () => setAskAiOpen(true)}
          onAdd={readOnly ? undefined : () => select('new')}
        />
      ) : (
        <DayTimeline
          date={date}
          items={items}
          checks={checks}
          bookings={bookings.data?.items ?? (bookings.isError ? [] : null)}
          me={book.me}
          members={members}
          selectedId={wide ? (selected?.id ?? null) : null}
          onOpen={(item) => select(item.id)}
        />
      )}
      {items.length > 0 && <p className="m-0 text-secondary text-ink-3">{t.hint}</p>}
      <Link to={routes.route(book.id, date)} className="flex min-h-target items-center text-[14px] font-medium">
        {t.day.route}
      </Link>
    </div>
  )

  return (
    <>
      <div className={cn(wide && 'grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] items-start gap-6')}>
        <div className="flex min-w-0 flex-col">
          <DayHeader
            book={book}
            dates={dates}
            day={day.data.day}
            readOnly={readOnly}
            onSelectDate={(d) => navigate(routes.day(book.id, d))}
            onEditDay={() => setDayEditorOpen(true)}
          />
          {timeline}
        </div>
        {wide && (
          <aside aria-label={editorOpen ? editorTitle : t.editor.editTitle} className="sticky top-4 pt-3 pr-page">
            <Card className="flex max-h-[calc(100dvh-120px)] flex-col gap-3 overflow-y-auto">
              {editorOpen ? (
                <>
                  <h2 className="m-0 text-section font-bold">{creating ? editorTitle : selected?.title}</h2>
                  {editor}
                </>
              ) : (
                <p className="m-0 text-secondary text-ink-3">{t.widePick}</p>
              )}
            </Card>
          </aside>
        )}
      </div>
      {!wide && (
        <BottomSheet open={editorOpen} onClose={() => select(null)} title={editorTitle}>
          {editor}
        </BottomSheet>
      )}
      <DayEditor
        bookId={book.id}
        day={day.data.day}
        me={book.me}
        members={members}
        open={dayEditorOpen}
        onClose={() => setDayEditorOpen(false)}
      />
      {expenseSheet.element}
      <AskAiSheet open={askAiOpen} onClose={() => setAskAiOpen(false)} bookTitle={book.title} dayLabel={dayLabel} />
    </>
  )
}
