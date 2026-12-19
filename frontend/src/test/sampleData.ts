import type { Item } from '@/api/types'
import { addDays } from '@/lib/time'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'

/** Helpers over the 示例之旅 in the mock db, shared by page tests. */
export function startDate(): string {
  const book = db.books[0]
  if (!book) throw new Error('no sample book')
  return book.start_date
}

/** The trip's day `n` (0 = the first day). */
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
