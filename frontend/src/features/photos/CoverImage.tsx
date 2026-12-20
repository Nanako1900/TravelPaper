import { useAttachment } from '@/api/attachments'
import type { Book } from '@/api/types'
import { copy } from '@/copy'
import { useImageSrc } from '@/features/attachments'

/** Save-Data or a 2g connection (not reported by iOS Safari): keep to the small preview. */
function lowData(): boolean {
  const c = (navigator as Navigator & { connection?: { saveData?: boolean; effectiveType?: string } }).connection
  return Boolean(c?.saveData) || /2g/.test(c?.effectiveType ?? '')
}

/**
 * The book's main cover picture for 今天's hero: the small preview first (it
 * fills the box at once, and is usually already loaded), then the full picture
 * fading in over it, which keeps the sharp top crisp on a phone screen. Draws
 * nothing until a picture is there: the hero's tint shows through, also offline.
 */
export function CoverImage({ book, className }: { book: Book; className?: string }) {
  const photo = useAttachment(book.id, book.cover_photo_id).data
  const thumb = useImageSrc(book.id, photo?.urls.thumb ?? null)
  const full = useImageSrc(book.id, photo && !lowData() ? photo.urls.content : null)
  const alt = copy.photos.coverAlt(book.title)
  return (
    <>
      {thumb && <img src={thumb} alt={full ? '' : alt} decoding="async" className={className} />}
      {full && <img src={full} alt={alt} decoding="async" className={className} />}
    </>
  )
}
