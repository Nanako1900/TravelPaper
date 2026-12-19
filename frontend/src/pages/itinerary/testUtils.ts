import { screen, within } from '@testing-library/react'
import { vi } from 'vitest'
import type { Item } from '@/api/types'
import { addDays } from '@/lib/time'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

/** Test helpers for the itinerary and route pages. */
export function startDate(): string {
  const book = db.books[0]
  if (!book) throw new Error('no sample book')
  return book.start_date
}

export function tripDay(n: number): string {
  return addDays(startDate(), n)
}

export function dbItem(title: string): Item {
  const item = db.items.find((i) => i.title === title)
  if (!item) throw new Error(`no item ${title}`)
  return item
}

/** Simulate another member saving an item first. */
export function editedByOther(title: string, patch: Partial<Item>): Item {
  const item = dbItem(title)
  Object.assign(item, patch, { version: item.version + 1, updated_by_member_id: SAMPLE.members.he })
  return item
}

/** The timeline's row titles, in order. */
export function timelineTitles(): string[] {
  const list = screen.getByRole('list', { name: /的安排$/ })
  return within(list)
    .getAllByRole('button')
    .map((b) => b.textContent ?? '')
}

/**
 * jsdom answers `(min-width: 1024px)` with true (its window is 1024px wide)
 * and ignores innerWidth changes, so tests pick the layout explicitly.
 */
export function setViewport(width: number): void {
  vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => {
    const min = /min-width:\s*(\d+)px/.exec(query)
    return {
      matches: min ? width >= Number(min[1]) : false,
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    }
  })
}
