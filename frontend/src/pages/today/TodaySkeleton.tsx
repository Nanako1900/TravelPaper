import { LoadingRegion, Skeleton } from '@/components/ui'

export function TodaySkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-4">
        <Skeleton className="h-10 w-40" />
        <Skeleton className="mt-4 h-4 w-28" />
        <Skeleton className="h-10 w-56" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-[86px]" />
        <Skeleton className="mt-2 h-[92px]" />
        <Skeleton className="mt-2 h-[180px]" />
      </div>
    </LoadingRegion>
  )
}
