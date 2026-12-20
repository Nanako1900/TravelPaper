import { LoadingRegion, Skeleton } from '@/components/ui'

/**
 * Shaped like the page: (header,) date strip, day head, a card of timeline
 * rows. Pages draw whatever they already know for real (the header from the
 * overview, the day head from its summary) and use the parts for the rest.
 */
export function ItinerarySkeleton({
  withStrip = true,
  withHeader = false,
}: {
  withStrip?: boolean
  withHeader?: boolean
}) {
  return (
    <LoadingRegion>
      {withHeader && (
        <div className="flex items-start justify-between gap-3 px-page pt-4">
          <div className="flex flex-col gap-2">
            <Skeleton className="h-[13px] w-20" />
            <Skeleton className="h-7 w-16" />
          </div>
          <Skeleton className="h-target w-[76px] rounded-pill" />
        </div>
      )}
      {withStrip && (
        <div className="px-page pt-3">
          <Skeleton className="h-[60px] rounded-control" />
        </div>
      )}
      <div className="flex flex-col gap-1 px-page pt-4">
        <Skeleton className="my-0.5 h-5 w-48" />
        <Skeleton className="my-0.5 h-4 w-36" />
        <Skeleton className="my-[13px] h-[18px] w-32" />
      </div>
      <TimelineSkeleton />
    </LoadingRegion>
  )
}

/** The card of a day's timeline while its items load. */
export function TimelineSkeleton() {
  return (
    <div className="px-page pt-3">
      <Skeleton className="h-[320px] rounded-card" />
    </div>
  )
}
