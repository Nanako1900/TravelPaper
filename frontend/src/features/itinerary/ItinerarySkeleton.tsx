import { LoadingRegion, Skeleton } from '@/components/ui'

/** Shaped like the page: date strip, day head, a few timeline rows. */
export function ItinerarySkeleton({ withStrip = true }: { withStrip?: boolean }) {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-3 px-page pt-4">
        {withStrip && <Skeleton className="h-[60px]" />}
        <Skeleton className="mt-2 h-6 w-48" />
        <Skeleton className="h-4 w-36" />
        <Skeleton className="mt-2 h-[260px]" />
      </div>
    </LoadingRegion>
  )
}
