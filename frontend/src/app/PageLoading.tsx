import { LoadingRegion, Skeleton } from '@/components/ui'

/**
 * Only when the app is opened straight on a page whose code has not arrived
 * (a cold start with nothing cached): a plain skeleton (ui.md §7, no spinners).
 * Moving between pages never shows it: the router keeps the current page until
 * the next one can draw.
 */
export function PageLoading() {
  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-content flex-col bg-ground">
      <LoadingRegion>
        <div className="flex flex-col gap-4 px-page pt-6">
          <Skeleton className="h-4 w-20" />
          <Skeleton className="h-8 w-40" />
          <Skeleton className="h-[160px]" />
        </div>
      </LoadingRegion>
    </div>
  )
}
