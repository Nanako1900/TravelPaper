import { LoadingRegion, Skeleton } from '@/components/ui'

/** While a lazily loaded page's code arrives: a plain skeleton (ui.md §7, no spinners). */
export function PageLoading() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-6">
        <Skeleton className="h-4 w-20" />
        <Skeleton className="h-8 w-40" />
        <Skeleton className="h-[160px]" />
      </div>
    </LoadingRegion>
  )
}
