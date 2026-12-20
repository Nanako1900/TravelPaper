import { LoadingRegion, Skeleton } from '@/components/ui'

/** Shaped like the book: a cover, a table of contents, a day of lines. */
export function ReaderSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-6">
        <Skeleton className="h-3 w-12" />
        <Skeleton className="h-10 w-3/4" />
        <Skeleton className="h-4 w-1/2" />
        <Skeleton className="h-4 w-2/5" />
        <Skeleton className="mt-4 h-40 w-full rounded-card" />
        <Skeleton className="mt-4 h-7 w-1/3" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-11/12" />
        <Skeleton className="h-4 w-4/5" />
      </div>
    </LoadingRegion>
  )
}
