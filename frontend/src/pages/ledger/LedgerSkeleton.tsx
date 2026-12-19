import { LoadingRegion, Skeleton } from '@/components/ui'

/** Shaped like the page: header, the sentence about me, three section cards. */
export function LedgerSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-6">
        <Skeleton className="h-7 w-24" />
        <Skeleton className="h-24 w-full rounded-card" />
        <Skeleton className="h-5 w-20" />
        <Skeleton className="h-40 w-full rounded-card" />
        <Skeleton className="h-5 w-24" />
        <Skeleton className="h-28 w-full rounded-card" />
      </div>
    </LoadingRegion>
  )
}
