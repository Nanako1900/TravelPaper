import type { Book, DaySummary, Item } from '@/api/types'
import { copy } from '@/copy'
import { formatDayLabel } from '@/lib/time'
import { PhotoSlot } from './PhotoSlot'

const t = copy.photos

/** The book's cover, with its credit (product design §8.6). */
export function BookCover({ book, managing, className }: { book: Book; managing?: boolean; className?: string }) {
  return (
    <PhotoSlot
      cover
      managing={managing}
      target={{ type: 'book', id: book.id }}
      photoIds={book.photo_ids}
      primaryId={book.cover_photo_id}
      targetVersion={book.version}
      alt={t.coverAlt(book.title)}
      readOnly={book.archived}
      className={className}
    />
  )
}

/** A day's 配图, in the day header of the itinerary. */
export function DayPhoto({ day, readOnly }: { day: DaySummary; readOnly: boolean }) {
  return (
    <PhotoSlot
      target={{ type: 'day', id: day.date }}
      photoIds={day.photo_ids}
      primaryId={day.photo_id}
      targetVersion={day.version}
      alt={t.dayAlt(formatDayLabel(day.date))}
      readOnly={readOnly}
    />
  )
}

/** An item's or place's 配图, in the item's editor. */
export function ItemPhoto({ item, readOnly }: { item: Item; readOnly: boolean }) {
  return (
    <section aria-label={t.heading} className="flex flex-col gap-1">
      <PhotoSlot
        target={{ type: 'item', id: item.id }}
        photoIds={item.photo_ids}
        primaryId={item.cover_photo_id}
        targetVersion={item.version}
        alt={t.itemAlt(item.title)}
        isPlace={item.type === 'stay' || item.type === 'sight'}
        readOnly={readOnly}
        managing
      />
    </section>
  )
}
