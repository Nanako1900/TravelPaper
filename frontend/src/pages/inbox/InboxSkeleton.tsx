import { routes } from '@/app/paths'
import { LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

/** The real header and intro at once; the two buttons and a row of pictures as blocks. */
export function InboxSkeleton({ bookId }: { bookId: string }) {
  const t = copy.inbox
  return (
    <div className="flex flex-col">
      <PageHeader title={t.title} eyebrow={t.eyebrow} backTo={routes.today(bookId)} />
      <div className="flex flex-col gap-3 px-page pt-2">
        <p className="m-0 text-secondary text-ink-2">{t.intro}</p>
        <Skeleton className="h-target w-48 rounded-control" />
      </div>
      <LoadingRegion>
        <div className="grid grid-cols-3 gap-2 px-page pt-4">
          <Skeleton className="aspect-square" />
          <Skeleton className="aspect-square" />
          <Skeleton className="aspect-square" />
        </div>
      </LoadingRegion>
    </div>
  )
}
