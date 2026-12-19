import { LoadingRegion, Skeleton } from '@/components/ui'

export function BookingsSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-4">
        <Skeleton className="h-6 w-16" />
        <Skeleton className="h-8 w-32" />
        <Skeleton className="mt-4 h-5 w-24" />
        <Skeleton className="h-[220px]" />
        <Skeleton className="mt-2 h-5 w-24" />
        <Skeleton className="h-[120px]" />
      </div>
    </LoadingRegion>
  )
}
