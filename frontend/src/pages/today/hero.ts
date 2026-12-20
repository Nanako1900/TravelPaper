import type { Book } from '@/api/types'

/** A frosted pill on the cover; the 44px target is the button or link around it (todayHero.css). */
export const glassPill = 'tp-glass inline-flex h-8 items-center rounded-pill px-3.5 text-[14px] font-semibold'

/** 今天 draws its cover as the header's background (TodayFrame) as soon as the overview says there is one. */
export function hasCover(book: Book | undefined): boolean {
  return Boolean(book?.cover_photo_id)
}

/** The quieter pill for 换封面: smaller, so it does not compete with the header's actions. */
export const smallGlassPill = 'tp-glass inline-flex h-7 items-center rounded-pill px-3 text-label font-medium'
