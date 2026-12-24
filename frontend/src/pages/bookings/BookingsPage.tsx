import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { useBookings, useCreateBooking, type BookingWrite, type MarkBookedBody, type NewBooking } from '@/api/bookings'
import { useBook, useNamedMembers } from '@/api/books'
import type { Book, Booking, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, EmptyState, ErrorState, PageHeader, SectionHeading, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { errorText } from '@/lib/errors'
import { todayIn } from '@/lib/time'
import { AddBookingSheet } from './AddBookingSheet'
import { BookingListRow } from './BookingListRow'
import { BookingsSkeleton } from './BookingsSkeleton'
import { EditBookingSheet } from './EditBookingSheet'
import { GROUP_ORDER, groupBookings, groupOf, type GroupKey } from './grouping'
import { MarkBookedSheet } from './MarkBookedSheet'
import { VoucherSheet } from './VoucherSheet'
import { useBookingRowActions, type RunOptions } from '@/features/bookings/useBookingRowActions'
import { fetchExpense } from '@/api/expenses'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'

const t = copy.bookings

type Sheet = { kind: 'edit' | 'mark' | 'voucher'; id: string } | { kind: 'add' } | null

/** /b/:bookId/bookings 预订清单 (product design §5.2, prototype Main.dc.html). */
export function BookingsPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const list = useBookings(bookId)

  if (overview.isPending || list.isPending) return <BookingsSkeleton bookId={bookId} />
  if (overview.isSuccess && list.isSuccess)
    return <BookingsView book={overview.data.book} members={members} bookings={list.data.items} />
  const failed = overview.isError ? overview : list
  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={t.title} backTo={routes.today(bookId)} />
      <div className="px-page">
        <ErrorState error={failed.error} onRetry={() => failed.refetch()} />
      </div>
    </div>
  )
}

function BookingsView({ book, members, bookings }: { book: Book; members: Member[]; bookings: Booking[] }) {
  const navigate = useNavigate()
  const toast = useUndoToast()
  const actions = useBookingRowActions(book.id)
  const create = useCreateBooking(book.id)
  const expenseSheet = useExpenseSheet(book, members)
  const [sheet, setSheet] = useState<Sheet>(null)
  const [pinned, setPinned] = useState<ReadonlyMap<string, GroupKey>>(new Map())
  const readOnly = book.archived
  const today = todayIn(book.timezone)
  const groups = groupBookings(bookings, book.me, pinned)
  const currencies = [...new Set([book.local_currency, book.settle_currency])]
  const open = sheet && sheet.kind !== 'add' ? bookings.find((b) => b.id === sheet.id) : undefined
  const close = () => setSheet(null)
  /** For an answer that comes later: closes the sheet it was sent from, not one opened since. */
  const closeThis = () => setSheet((now) => (now === sheet ? null : now))
  const latest = useRef(sheet)
  useEffect(() => {
    latest.current = sheet
  }, [sheet])
  const isCovered = () => latest.current !== null && latest.current !== sheet

  const write = (b: Booking, w: BookingWrite, fromSheet = false, more: RunOptions = {}) => {
    setPinned((m) => new Map(m).set(b.id, m.get(b.id) ?? groupOf(b, book.me)))
    actions.run(b, w, { ...more, isCovered, onSettled: fromSheet ? closeThis : undefined })
  }

  /** 记到账本 recorded an expense with the defaults; open it in the 记一笔 sheet to check how it is split. */
  const markBooked = (b: Booking, body: MarkBookedBody) => {
    const recorded: RunOptions = body.record_expense
      ? {
          message: copy.ledger.entry.recorded,
          onSuccess: (saved) => {
            if (saved?.expense_id)
              fetchExpense(book.id, saved.expense_id)
                .then((expense) => expenseSheet.open({ kind: 'edit', expense }))
                .catch((err: unknown) => toast.show({ message: errorText(err) }))
          },
        }
      : {}
    write(b, { kind: 'mark-booked', body }, true, recorded)
  }

  const add = (input: NewBooking) =>
    create.mutate(input, {
      onSuccess: ({ changeSetId }) => {
        toast.show({ message: t.toast.create, onUndo: actions.undo(changeSetId) })
        closeThis()
      },
    })

  const openAdd = () => {
    create.reset()
    setSheet({ kind: 'add' })
  }

  return (
    <div className="flex flex-col gap-1">
      <PageHeader
        title={t.title}
        backTo={routes.today(book.id)}
        action={!readOnly && <Button onClick={openAdd}>{t.add}</Button>}
      />
      {bookings.length === 0 && (
        <div className="px-page pt-5">
          <EmptyState
            message={t.emptyBody}
            onAskAi={readOnly ? undefined : () => void navigate(routes.connectAi())}
            onAdd={readOnly ? undefined : openAdd}
          />
        </div>
      )}
      {GROUP_ORDER.filter((key) => groups[key].length > 0).map((key) => (
        <section key={key} aria-labelledby={`bookings-${key}`} className="flex flex-col gap-3 px-page pt-6">
          <SectionHeading id={`bookings-${key}`} aside={t.groupCount(groups[key].length)}>
            {t.groups[key]}
          </SectionHeading>
          <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
            {groups[key].map((b) => (
              <BookingListRow
                key={b.id}
                booking={b}
                book={book}
                me={book.me}
                members={members}
                today={today}
                readOnly={readOnly}
                busy={actions.pending.has(b.id)}
                pendingKind={actions.pending.get(b.id)}
                conflict={actions.conflictOn(b.id)}
                onClaim={() => write(b, { kind: 'claim' })}
                onMarkBooked={() => setSheet({ kind: 'mark', id: b.id })}
                onEdit={() => setSheet({ kind: 'edit', id: b.id })}
                onVoucher={() => setSheet({ kind: 'voucher', id: b.id })}
                onUseTheirs={() => actions.useTheirs(b.id)}
                onUseMine={() => actions.useMine(b.id)}
              />
            ))}
          </ul>
        </section>
      ))}
      {sheet?.kind === 'add' && (
        <AddBookingSheet
          busy={create.isPending}
          error={create.error ? errorText(create.error) : null}
          onSubmit={add}
          onClose={close}
        />
      )}
      {sheet?.kind === 'mark' && open && (
        <MarkBookedSheet
          booking={open}
          currencies={currencies}
          busy={actions.pending.has(open.id)}
          onSubmit={(body) => markBooked(open, body)}
          onClose={close}
        />
      )}
      {sheet?.kind === 'edit' && open && (
        <EditBookingSheet
          booking={open}
          me={book.me}
          members={members}
          currencies={currencies}
          busy={actions.pending.has(open.id)}
          onWrite={(seen, w) => write(seen, w, true)}
          onClose={close}
        />
      )}
      {sheet?.kind === 'voucher' && open && <VoucherSheet booking={open} onClose={close} />}
      {expenseSheet.element}
    </div>
  )
}
