import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { Booking, ListResponse } from './types'

const enc = encodeURIComponent

/** GET /books/{id}/bookings */
export function useBookings(bookId: string) {
  return useQuery({
    queryKey: keys.bookings(bookId),
    queryFn: ({ signal }) => getJson<ListResponse<Booking>>(`/books/${enc(bookId)}/bookings`, { signal }),
  })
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
 * back as `version_conflict` (ASSUMPTION: api.md only requires it for PATCH/DELETE).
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

/** Replace one booking in the cached list. */
export function putBookingInCache(qc: ReturnType<typeof useQueryClient>, bookId: string, next: Booking): void {
  qc.setQueryData<ListResponse<Booking>>(keys.bookings(bookId), (old) =>
    old ? { ...old, items: old.items.map((b) => (b.id === next.id ? next : b)) } : old,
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
