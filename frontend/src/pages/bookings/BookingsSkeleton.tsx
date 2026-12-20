import { routes } from '@/app/paths'
import { LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

/** The real header at once; the groups as blocks shaped like a section of rows. */
export function BookingsSkeleton({ bookId }: { bookId: string }) {
  return (
    <div className="flex flex-col gap-1">
      <PageHeader
        title={copy.bookings.title}
        backTo={routes.today(bookId)}
        action={<Skeleton className="h-target w-[76px] rounded-control" />}
      />
      <LoadingRegion>
        <div className="flex flex-col gap-3 px-page pt-6">
          <Skeleton className="h-6 w-16" />
          <Skeleton className="h-[360px] rounded-card" />
        </div>
        <div className="flex flex-col gap-3 px-page pt-6">
          <Skeleton className="h-6 w-20" />
          <Skeleton className="h-[240px] rounded-card" />
        </div>
      </LoadingRegion>
    </div>
  )
}
