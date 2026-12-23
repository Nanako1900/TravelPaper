import { LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

/**
 * Shaped like the page, block for block: the real header (with the book's
 * name once it is known), the sentence about me, 每个人, 怎么结清. Heights
 * follow the real blocks; change them together.
 */
export function LedgerSkeleton({ bookTitle }: { bookTitle?: string }) {
  return (
    <div className="flex flex-col gap-1">
      <PageHeader title={copy.ledger.title} eyebrow={bookTitle ?? <Skeleton className="my-0.5 h-3.5 w-20" />} />
      <LoadingRegion>
        <div className="px-page pt-4">
          <Skeleton className="h-[300px] rounded-card" />
        </div>
        <div className="flex flex-col gap-3 px-page pt-6">
          <Skeleton className="h-6 w-16" />
          <Skeleton className="h-[253px] rounded-card" />
        </div>
        <div className="flex flex-col gap-3 px-page pt-6">
          <Skeleton className="h-6 w-20" />
          <Skeleton className="h-[218px] rounded-card" />
        </div>
      </LoadingRegion>
    </div>
  )
}
