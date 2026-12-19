import { LoadingRegion, Skeleton } from '@/components/ui'

export function InboxSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-4">
        <Skeleton className="h-6 w-16" />
        <Skeleton className="h-8 w-28" />
        <Skeleton className="h-11 w-48" />
        <div className="grid grid-cols-3 gap-2">
          <Skeleton className="aspect-square" />
          <Skeleton className="aspect-square" />
          <Skeleton className="aspect-square" />
        </div>
      </div>
    </LoadingRegion>
  )
}
