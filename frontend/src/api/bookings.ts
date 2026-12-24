import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getAllPages, request } from './client'
import { keys } from './keys'
import type { Booking, ListResponse, Money } from './types'

const enc = encodeURIComponent

/** GET /books/{id}/bookings — every page (`limit=100`, following `next_cursor`). */
export const bookingsQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.bookings(bookId),
    queryFn: ({ signal }): Promise<ListResponse<Booking>> =>
      getAllPages<Booking>(`/books/${enc(bookId)}/bookings`, { signal }),
  })

export function useBookings(bookId: string) {
  return useQuery(bookingsQuery(bookId))
}

export type BookingAction = 'claim' | 'unclaim' | 'mark-booked'

export interface BookingActionInput {
  booking: Booking
  action: BookingAction
}

export interface BookingActionResult {
  booking: Booking
  changeSetId: string | null
}

/**
 * POST /books/{id}/bookings/{bid}/claim | unclaim | mark-booked.
 * Sends `If-Match` with the version the user saw, so a concurrent claim comes
 * back as `version_conflict` (api.md 并发: action-style POSTs carry If-Match).
 */
export async function bookingAction(
  bookId: string,
  { booking, action }: BookingActionInput,
): Promise<BookingActionResult> {
  const res = await request<Booking>(`/books/${enc(bookId)}/bookings/${enc(booking.id)}/${action}`, {
    method: 'POST',
    ifMatch: booking.version,
  })
  return { booking: res.data, changeSetId: res.changeSetId }
}

/** Replace one booking in the cached list with what the server answered, unless that version or a newer one is there already. */
export function putBookingInCache(qc: ReturnType<typeof useQueryClient>, bookId: string, next: Booking): void {
  qc.setQueryData<ListResponse<Booking>>(keys.bookings(bookId), (old) =>
    old ? { ...old, items: old.items.map((b) => (b.id === next.id && b.version < next.version ? next : b)) } : old,
  )
}

export function useBookingAction(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: BookingActionInput) => bookingAction(bookId, input),
    onSuccess: ({ booking }) => {
      putBookingInCache(qc, bookId, booking)
      void qc.invalidateQueries({ queryKey: keys.book(bookId), exact: true })
    },
  })
}

// ---------------------------------------------------------------------------
// Every write the 预订清单 page makes. Each one that touches an existing booking
// sends `If-Match` with the version the user saw (contract decision 2026-12-19).
// ---------------------------------------------------------------------------

/** Body of POST …/mark-booked. Both optional (product design §5.2). */
export interface MarkBookedBody {
  paid?: Money | null
  confirmation_no?: string | null
  /** Milestone 2: also record `paid` as an expense, in the same change set (api.md). */
  record_expense?: boolean
}

/** The fields the edit sheet may change (JSON Merge Patch). */
export type BookingPatch = Partial<
  Pick<
    Booking,
    'title' | 'assignee_member_id' | 'due_date' | 'free_cancel_until' | 'note' | 'paid' | 'confirmation_no' | 'status'
  >
>

/** POST /books/{id}/bookings — a booking that is not tied to an itinerary item. */
export type NewBooking = Pick<Booking, 'title'> & Partial<Pick<Booking, 'due_date' | 'note' | 'assignee_member_id'>>

export type BookingWrite =
  | { kind: 'claim' }
  | { kind: 'unclaim' }
  | { kind: 'mark-booked'; body?: MarkBookedBody }
  | { kind: 'edit'; patch: BookingPatch }
  | { kind: 'drop' }
  | { kind: 'reopen' }
  | { kind: 'delete' }

export type BookingWriteKind = BookingWrite['kind']

export interface BookingWriteInput {
  booking: Booking
  write: BookingWrite
}

export interface BookingWriteResult {
  /** null after a delete */
  booking: Booking | null
  changeSetId: string | null
}

const bookingPath = (bookId: string, bookingId: string) => `/books/${enc(bookId)}/bookings/${enc(bookingId)}`

function patchFor(write: BookingWrite): BookingPatch | null {
  if (write.kind === 'edit') return write.patch
  if (write.kind === 'drop') return { status: 'dropped' }
  if (write.kind === 'reopen') return { status: 'todo' }
  return null
}

export async function writeBooking(bookId: string, { booking, write }: BookingWriteInput): Promise<BookingWriteResult> {
  const path = bookingPath(bookId, booking.id)
  if (write.kind === 'delete') {
    const res = await request<null>(path, { method: 'DELETE', ifMatch: booking.version })
    return { booking: null, changeSetId: res.changeSetId }
  }
  const patch = patchFor(write)
  if (patch) {
    const res = await request<Booking>(path, { method: 'PATCH', ifMatch: booking.version, body: patch })
    return { booking: res.data, changeSetId: res.changeSetId }
  }
  const body = write.kind === 'mark-booked' ? (write.body ?? {}) : undefined
  const res = await request<Booking>(`${path}/${write.kind}`, { method: 'POST', ifMatch: booking.version, body })
  return { booking: res.data, changeSetId: res.changeSetId }
}

/** Drop one booking from the cached list. */
export function removeBookingFromCache(qc: ReturnType<typeof useQueryClient>, bookId: string, id: string): void {
  qc.setQueryData<ListResponse<Booking>>(keys.bookings(bookId), (old) =>
    old ? { ...old, items: old.items.filter((b) => b.id !== id) } : old,
  )
}

/** Any write to an existing booking; the counts in the overview are refetched. */
export function useBookingWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: BookingWriteInput) => writeBooking(bookId, input),
    onSuccess: ({ booking }, { booking: old }) => {
      if (booking) putBookingInCache(qc, bookId, booking)
      else removeBookingFromCache(qc, bookId, old.id)
      void qc.invalidateQueries({ queryKey: keys.book(bookId), exact: true })
      if (booking?.expense_id !== old.expense_id) void qc.invalidateQueries({ queryKey: keys.ledger(bookId) })
    },
  })
}

/** POST /books/{id}/bookings */
export function useCreateBooking(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (input: NewBooking) => {
      const res = await request<Booking>(`/books/${enc(bookId)}/bookings`, { method: 'POST', body: input })
      return { booking: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}
