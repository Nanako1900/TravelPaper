import type { Book } from '@/api/types'
import { BottomSheet } from '@/components/ui'
import { copy } from '@/copy'
import { BookCover } from './slots'

/**
 * Everything about the cover, out of 今天's first screen: the main picture with
 * its credit, every cover picture with 设为主图 and 删掉, and 再加一张封面图 —
 * the same PhotoSlot as anywhere else. Stays open when the last picture goes
 * (it then offers 加封面), so 撤回 still has somewhere to bring it back.
 */
export function CoverSheet({ book, onClose }: { book: Book; onClose: () => void }) {
  return (
    <BottomSheet open onClose={onClose} title={copy.photos.sheet.titleCover}>
      <BookCover book={book} managing />
    </BottomSheet>
  )
}
