import { LoadingRegion, Skeleton } from '@/components/ui'

/**
 * Shaped like the book's opening, block for block: the eyebrow, the title,
 * dates, the route, the people, the line of buttons (in the app only, not on
 * the public page), then the table of contents. Heights follow the real blocks; change them together.
 */
export function ReaderSkeleton({ withActions = true }: { withActions?: boolean }) {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-8 px-page pb-10">
        <div className="flex flex-col gap-4 pt-6">
          <Skeleton className="h-[17px] w-10" />
          <Skeleton className="h-[42px] w-44" />
          <Skeleton className="h-[29px] w-48" />
          <Skeleton className="h-8 w-28" />
          <Skeleton className="h-[25px] w-56" />
          {withActions && <Skeleton className="h-[96px] w-full" />}
        </div>
        <Skeleton className="h-[420px] rounded-card" />
      </div>
    </LoadingRegion>
  )
}
