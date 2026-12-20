import type { Book } from '@/api/types'
import { LoadingRegion, Skeleton } from '@/components/ui'

/**
 * Shaped like 今天 on the road, block for block (header, cover line, the day's
 * title, 和你有关, 下一站), so the page fills in without moving. Heights follow
 * the real blocks; change them together.
 */
export function TodaySkeleton() {
  return (
    <LoadingRegion>
      <div className="flex items-center justify-between gap-3 px-page pt-4">
        <div className="flex flex-col gap-2">
          <Skeleton className="h-[13px] w-16" />
          <Skeleton className="h-[18px] w-28" />
        </div>
        <div className="flex items-center gap-2.5">
          <Skeleton className="h-[30px] w-[72px] rounded-pill" />
          <Skeleton className="h-target w-[64px] rounded-pill" />
        </div>
      </div>
      <CoverPlaceholder />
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
    </LoadingRegion>
  )
}

/**
 * The room the cover takes while its code arrives: the 加封面 line when there
 * is no picture yet, a picture-shaped block when there is one.
 */
export function CoverPlaceholder({ book }: { book?: Book }) {
  const pictures = book ? (book.photo_ids?.length ?? (book.cover_photo_id ? 1 : 0)) : 0
  if (book?.archived && pictures === 0) return null
  return (
    <div className="px-page pt-3" aria-hidden="true">
      {pictures > 0 ? (
        <Skeleton className="aspect-[3/2] max-h-56 w-full rounded-control" />
      ) : (
        <div className="min-h-target" />
      )}
    </div>
  )
}
