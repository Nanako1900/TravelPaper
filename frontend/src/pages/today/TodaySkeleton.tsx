import type { Book } from '@/api/types'
import { LoadingRegion, Skeleton } from '@/components/ui'
import { hasCover } from './hero'
import { HeroBackdrop } from './HeroBackdrop'

/**
 * Shaped like 今天 on the road, block for block (header, cover, the day's
 * title, 和你有关, 下一站), so the page fills in without moving. Heights follow
 * the real blocks; change them together. When the overview is already known
 * (only the reminders are awaited) and the book has a cover, the cover's box
 * and tint are drawn as on the page (TodayFrame), with the header on it.
 */
export function TodaySkeleton({ book }: { book?: Book }) {
  const cover = hasCover(book)
  const header = (
    <div className="flex items-center justify-between gap-3 px-page pt-4">
      <div className="flex flex-col gap-2">
        <Skeleton className="h-[13px] w-16" />
        <Skeleton className="h-[18px] w-28" />
      </div>
      <div className="flex items-center gap-2.5">
        <Skeleton className="h-[30px] w-[72px] rounded-pill" />
        <Skeleton className={cover ? 'h-8 w-[64px] rounded-pill' : 'h-target w-[64px] rounded-pill'} />
      </div>
    </div>
  )
  return (
    <LoadingRegion>
      <div className="tp-today relative isolate flex flex-col">
        {cover ? (
          <>
            <HeroBackdrop />
            <div className="tp-hero-top flex flex-col">{header}</div>
          </>
        ) : (
          <>
            {header}
            <CoverPlaceholder book={book} />
          </>
        )}
        <div className="flex flex-col gap-1.5 px-page pb-1 pt-6">
          <Skeleton className="h-[17px] w-40" />
          <Skeleton className="h-[42px] w-52" />
          <Skeleton className="h-[21px] w-24" />
        </div>
        <div className="flex flex-col gap-3 px-page pt-6">
          <Skeleton className="h-6 w-20" />
          <Skeleton className="h-[93px] rounded-card" />
        </div>
        <div className="flex flex-col gap-3 px-page pt-5">
          <Skeleton className="h-6 w-20" />
          <Skeleton className="h-[157px] rounded-card" />
        </div>
      </div>
    </LoadingRegion>
  )
}

/** The room the 加封面 line takes while its code arrives (a book with a cover draws it as the header's background). */
export function CoverPlaceholder({ book }: { book?: Book }) {
  if (book?.archived) return null
  return <div className="min-h-target px-page pt-3" aria-hidden="true" />
}
