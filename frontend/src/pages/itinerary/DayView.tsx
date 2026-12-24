import { useState, type ReactNode } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { useBookings } from '@/api/bookings'
import { useItineraryDay } from '@/api/days'
import type { Book, Booking, DayDetail, DaySummary, Item, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { BottomSheet, Button, Card, EmptyState, ErrorState, LoadingRegion } from '@/components/ui'
import { copy } from '@/copy'
import { itemDetail } from '@/copy/itemDetail'
import { cn } from '@/lib/cn'
import { formatDayLabel, todayIn } from '@/lib/time'
import { AskAiSheet } from './AskAiSheet'
import { DayEditor } from './DayEditor'
import { DayGaps } from './DayGaps'
import { DayHeader, DayStrip } from './DayHeader'
import { DayTimeline } from './DayTimeline'
import { expensePrefill } from './detailFacts'
import { ItemDetail } from './ItemDetail'
import { ItemEditor, type ItemEditorProps } from './ItemEditor'
import { ItinerarySkeleton, TimelineSkeleton } from '@/features/itinerary/ItinerarySkeleton'
import { useItemActions } from './useItemActions'
import { useOpening } from './useOpening'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { AlbumEntry } from '@/features/album/AlbumEntry'

const t = copy.itinerary

interface Props {
  book: Book
  members: Member[]
  dates: string[]
  date: string
  /** The day from the overview: its head is drawn from it while the items load. */
  summary?: DaySummary
  wide: boolean
  /** The item open beside the day (wide screens only; on a phone the detail is a page of its own). */
  itemId: string | null
}

/** Two columns from 1024px; the day alone on a phone. */
function Columns({ wide, children }: { wide: boolean; children: ReactNode }) {
  return <div className={cn(wide && 'grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] items-start gap-6')}>{children}</div>
}

/**
 * One day: the date strip, then the day's head and timeline (`.tp-day-content`,
 * which slides by date when the day changes), and on a wide screen the item's
 * detail or editor in the right column. A row opens the item's detail
 * (README "Item detail"); `?item=new` opens the editor for a new one.
 */
export function DayView({ book, members, dates, date, summary, wide, itemId }: Props) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const day = useItineraryDay(book.id, date)
  const bookings = useBookings(book.id)
  const [dayEditorOpen, setDayEditorOpen] = useState(false)
  const [askAiOpen, setAskAiOpen] = useState(false)
  const expenseSheet = useExpenseSheet(book, members)
  const readOnly = book.archived
  const selectDate = (d: string) => navigate(routes.day(book.id, d))
  const toDay = () => navigate(routes.day(book.id, date), { replace: true, preventScrollReset: true })
  const openItem = (id: string, replace = false) =>
    navigate(routes.item(book.id, date, id), { replace, preventScrollReset: wide })

  const opening = useOpening()
  const actions = useItemActions(book.id, {
    onSaved: (item: Item, created: boolean) => {
      opening.finish()
      // A new item opens beside the day on a wide screen; a saved one goes back from 编辑 to its detail.
      if (created && wide) openItem(item.id, true)
      else setParams({}, { replace: true, preventScrollReset: true })
    },
    onGone: toDay,
  })
  const legacy = params.get('item')

  // Links from before the detail existed (`?item=<id>`) open the detail.
  if (legacy && legacy !== 'new') return <Navigate to={routes.item(book.id, date, legacy)} replace />

  const strip = <DayStrip dates={dates} date={date} onSelectDate={selectDate} />
  if (day.isPending) {
    // The strip and the day's head are known already: only the timeline waits.
    if (!summary) return <ItinerarySkeleton />
    // The same tree as below up to the head, so the date strip stays mounted when the items arrive.
    return (
      <Columns wide={wide}>
        <div className="flex min-w-0 flex-col">
          {strip}
          <div className="tp-day-content flex flex-col">
            <DayHeader book={book} day={summary} readOnly={readOnly} onEditDay={() => undefined} />
            <LoadingRegion>
              <TimelineSkeleton />
            </LoadingRegion>
          </div>
        </div>
      </Columns>
    )
  }
  if (day.isError) {
    return (
      <>
        {strip}
        <div className="tp-day-content px-page pt-4">
          <ErrorState error={day.error} onRetry={() => day.refetch()} />
        </div>
      </>
    )
  }

  const { items, checks } = day.data
  const creating = legacy === 'new' && !opening.isFinished && !readOnly
  const selected = itemId ? (items.find((i) => i.id === itemId) ?? null) : null
  // An item that is not (or no longer) on this day: show the day.
  if (itemId && !selected) return <Navigate to={routes.day(book.id, date)} replace />
  const editing = selected !== null && params.get('edit') === '1' && !opening.isFinished && !readOnly
  const editorProps: ItemEditorProps = {
    actions,
    me: book.me,
    members,
    readOnly,
    item: creating ? null : selected,
    date,
    dayItems: items,
    dates,
  }
  const editor = (creating || editing) && (
    <ItemEditor key={`${creating ? 'new' : selected?.id} ${opening.formKey}`} {...editorProps} />
  )

  const timeline = (
    <div className="flex flex-col gap-3 px-page pt-3">
      {items.length === 0 ? (
        <EmptyState
          message={t.empty}
          onAskAi={readOnly ? undefined : () => setAskAiOpen(true)}
          onAdd={readOnly ? undefined : () => setParams({ item: 'new' }, { replace: true })}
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
          today={todayIn(book.timezone)}
          onOpen={(item) => openItem(item.id, wide && itemId !== null)}
        />
      )}
      {items.length > 0 && <p className="m-0 text-secondary text-ink-3">{t.hint}</p>}
      <Link to={routes.route(book.id, date)} className="flex min-h-target items-center text-[14px] font-medium">
        {t.day.route}
      </Link>
      <AlbumEntry bookId={book.id} date={date} readOnly={readOnly} />
    </div>
  )

  return (
    <>
      <Columns wide={wide}>
        <div className="flex min-w-0 flex-col">
          {strip}
          <div className="tp-day-content flex flex-col">
            <DayHeader book={book} day={day.data.day} readOnly={readOnly} onEditDay={() => setDayEditorOpen(true)} />
            {!readOnly && (
              <DayGaps
                bookId={book.id}
                date={date}
                items={items}
                onEditDay={() => setDayEditorOpen(true)}
                onAddItem={() => setParams({ item: 'new' }, { replace: true })}
              />
            )}
            {timeline}
          </div>
        </div>
        {wide && (
          <WidePanel
            book={book}
            members={members}
            day={day.data}
            selected={selected}
            creating={creating}
            editing={editing}
            editor={editor}
            bookings={bookings.data?.items ?? (bookings.isError ? [] : null)}
            onEdit={() => setParams({ edit: '1' }, { replace: true, preventScrollReset: true })}
            onCloseEditor={() => setParams({}, { replace: true, preventScrollReset: true })}
            onRecordExpense={(item) => expenseSheet.open({ kind: 'create', prefill: expensePrefill(item) })}
          />
        )}
      </Columns>
      {!wide && (
        <BottomSheet open={creating} onClose={() => setParams({}, { replace: true })} title={t.editor.newTitle}>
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
      <AskAiSheet
        open={askAiOpen}
        onClose={() => setAskAiOpen(false)}
        bookTitle={book.title}
        dayLabel={formatDayLabel(date)}
      />
    </>
  )
}

interface PanelProps {
  book: Book
  members: Member[]
  day: DayDetail
  selected: Item | null
  creating: boolean
  editing: boolean
  editor: ReactNode
  bookings: Booking[] | null
  onEdit: () => void
  onCloseEditor: () => void
  onRecordExpense: (item: Item) => void
}

/** The right column (≥ 1024px): the open item's detail, its editor after 编辑, or the new item's editor. */
function WidePanel(props: PanelProps) {
  const { book, members, day, selected, creating, editing, editor } = props
  const readOnly = book.archived
  const title = creating ? t.editor.newTitle : editing ? itemDetail.editTitle : (selected?.title ?? t.editor.editTitle)
  return (
    <aside aria-label={title} className="tp-item-panel sticky top-4 pt-3 pr-page">
      <Card className="flex max-h-[calc(100dvh-120px)] flex-col gap-3 overflow-y-auto">
        {creating || editing ? (
          <>
            <div className="flex items-center justify-between gap-3">
              <h2 className="m-0 text-section font-bold">{creating ? t.editor.newTitle : selected?.title}</h2>
              {editing && (
                <Button variant="link" onClick={props.onCloseEditor}>
                  {itemDetail.backToDetail}
                </Button>
              )}
            </div>
            {editor}
          </>
        ) : selected ? (
          <>
            {!readOnly && (
              <Button
                variant="link"
                className="self-end"
                aria-label={itemDetail.editNamed(selected.title)}
                onClick={props.onEdit}
              >
                {itemDetail.edit}
              </Button>
            )}
            <ItemDetail
              variant="panel"
              book={book}
              members={members}
              item={selected}
              dayItems={day.items}
              legs={day.legs}
              bookings={props.bookings}
              readOnly={readOnly}
              onRecordExpense={props.onRecordExpense}
            />
          </>
        ) : (
          <p className="m-0 text-secondary text-ink-3">{t.widePick}</p>
        )}
      </Card>
    </aside>
  )
}
