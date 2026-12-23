import { Navigate, useNavigate, useSearchParams } from 'react-router'
import { useBookings } from '@/api/bookings'
import { useItineraryDay } from '@/api/days'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { BackLink, BottomSheet, Button, ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { itemDetail } from '@/copy/itemDetail'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { expensePrefill } from './detailFacts'
import { ItemDetail } from './ItemDetail'
import { ItemEditor } from './ItemEditor'
import { useItemActions } from './useItemActions'
import { useOpening } from './useOpening'

const t = itemDetail

interface Props {
  book: Book
  members: Member[]
  dates: string[]
  date: string
  itemId: string
}

/** The top of the detail page: 返回这一天 on the left, 编辑 on the right (secondary, ui.md §6). */
function TopBar({ book, date, onEdit }: { book: Book; date: string; onEdit?: () => void }) {
  return (
    <div className="flex min-h-target items-center justify-between gap-3 px-page pt-2">
      <BackLink to={routes.day(book.id, date)}>{t.back}</BackLink>
      {onEdit && (
        <Button variant="link" onClick={onEdit}>
          {t.edit}
        </Button>
      )}
    </div>
  )
}

/** Shaped like the detail: picture box, tags, title, time, two blocks. */
function DetailSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-3">
        <Skeleton className="h-5 w-24" />
        <Skeleton className="h-8 w-3/4" />
        <Skeleton className="h-5 w-1/2" />
        <Skeleton className="h-24 w-full" />
        <Skeleton className="h-24 w-full" />
      </div>
    </LoadingRegion>
  )
}

/**
 * /b/:bookId/days/:date/items/:itemId on a phone (README "Item detail"): the
 * item's detail as a page of its own, pushed from the right like any subpage.
 * 编辑 opens the existing editor over it (`?edit=1`, so a reload keeps it).
 * It reads the day already in the cache, so it opens offline too.
 */
export function ItemDetailPage({ book, members, dates, date, itemId }: Props) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const day = useItineraryDay(book.id, date)
  const bookings = useBookings(book.id)
  const expenseSheet = useExpenseSheet(book, members)
  const readOnly = book.archived
  const closeEditor = () => setParams({}, { replace: true })
  const opening = useOpening()
  const actions = useItemActions(book.id, {
    onSaved: () => {
      opening.finish()
      closeEditor()
    },
    onGone: () => navigate(routes.day(book.id, date), { replace: true }),
  })

  if (day.isPending) {
    return (
      <>
        <TopBar book={book} date={date} />
        <DetailSkeleton />
      </>
    )
  }
  if (day.isError) {
    return (
      <>
        <TopBar book={book} date={date} />
        <div className="px-page pt-4">
          <ErrorState error={day.error} onRetry={() => day.refetch()} />
        </div>
      </>
    )
  }
  const items = day.data.items
  const item = items.find((i) => i.id === itemId)
  // Deleted, or moved to another day by someone: back to the day it was on.
  if (!item) return <Navigate to={routes.day(book.id, date)} replace />
  const editing = params.get('edit') === '1' && !opening.isFinished && !readOnly

  return (
    <div className="flex flex-col gap-3 pb-6">
      <TopBar
        book={book}
        date={date}
        onEdit={readOnly ? undefined : () => setParams({ edit: '1' }, { replace: true })}
      />
      <ItemDetail
        variant="page"
        book={book}
        members={members}
        item={item}
        dayItems={items}
        legs={day.data.legs}
        bookings={bookings.data?.items ?? (bookings.isError ? [] : null)}
        readOnly={readOnly}
        onRecordExpense={(it) => expenseSheet.open({ kind: 'create', prefill: expensePrefill(it) })}
      />
      <BottomSheet open={editing} onClose={closeEditor} title={t.editTitle}>
        {editing && (
          <ItemEditor
            key={`${item.id} ${opening.formKey}`}
            actions={actions}
            me={book.me}
            members={members}
            readOnly={readOnly}
            item={item}
            date={date}
            dayItems={items}
            dates={dates}
          />
        )}
      </BottomSheet>
      {expenseSheet.element}
    </div>
  )
}
