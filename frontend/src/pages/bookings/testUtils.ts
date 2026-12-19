import { screen } from '@testing-library/react'
import type { Booking } from '@/api/types'
import { db } from '@/mocks/db'

/** The list row that shows `title`. */
export function row(title: string): HTMLElement {
  const el = screen.getByText(title).closest('li')
  if (!el) throw new Error(`no row for ${title}`)
  return el
}

/** The booking as the mock backend has it now. */
export function stored(id: string): Booking {
  const b = db.bookings.find((x) => x.id === id)
  if (!b) throw new Error(`no booking ${id}`)
  return b
}
