import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { useBook, useNamedMembers } from '@/api/books'
import { useChangeFeed, useHeldChanges } from '@/api/changes'
import type { Book, ChangeSet, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { Button, EmptyState, ErrorState, LoadingRegion, PageHeader, SectionHeading, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { firstLoad } from '@/lib/firstLoad'
import { ChangeGroup, type GroupContext } from './ChangeGroup'
import { ConfirmOutcome } from './ConfirmOutcome'
import { HeldGroup, type Confirmed } from './HeldGroup'
import { TrashSection } from './TrashSection'

const t = copy.activity

/** The header is real at once; the groups below are blocks until both lists are here. */
function ActivitySkeleton({ bookId }: { bookId: string }) {
  return (
    <div className="flex flex-col">
      <PageHeader title={t.title} backTo={routes.today(bookId)} />
      <p className="m-0 px-page pt-2 text-secondary text-ink-3">{t.intro}</p>
      <ListSkeleton />
    </div>
  )
}

function ListSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-3 px-page pt-6">
        <Skeleton className="h-[140px] rounded-card" />
        <Skeleton className="h-[140px] rounded-card" />
        <Skeleton className="h-[140px] rounded-card" />
      </div>
    </LoadingRegion>
  )
}

/** /b/:bookId/activity 动态 (architecture.md §4.3, product design §9.4, prototype Connect.dc.html). */
export function ActivityPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  if (overview.isPending) return <ActivitySkeleton bookId={bookId} />
  if (overview.isError) {
    return (
      <div className="flex flex-col gap-4">
        <PageHeader title={t.title} backTo={routes.today(bookId)} />
        <div className="px-page">
          <ErrorState error={overview.error} onRetry={() => overview.refetch()} />
        </div>
      </div>
    )
  }
  return <ActivityView book={overview.data.book} members={members} />
}

function HeldSection({ ctx }: { ctx: GroupContext }) {
  const held = useHeldChanges(ctx.bookId)
  const [done, setDone] = useState<Confirmed | null>(null)
  const { hash } = useLocation()
  const ready = held.isSuccess
  // The 提醒 held_change_set links here (`#held`); jump once the groups are on screen.
  useEffect(() => {
    if (ready && hash === '#held') document.getElementById('held')?.scrollIntoView?.({ block: 'start' })
  }, [ready, hash])
  if (held.isError) {
    return (
      <div className="px-page pt-5">
        <ErrorState error={held.error} onRetry={() => held.refetch()} />
      </div>
    )
  }
  const items = held.data?.items ?? []
  if (items.length === 0 && !done) return null
  return (
    <section id="held" aria-labelledby="held-h" className="flex scroll-mt-4 flex-col gap-3 px-page pt-6">
      <SectionHeading id="held-h">{t.held.heading}</SectionHeading>
      {items.length > 0 && <p className="m-0 text-secondary text-ink-3">{t.held.body}</p>}
      {done && <ConfirmOutcome done={done} />}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-attention-soft bg-surface p-0">
          {items.map((cs) => (
            <HeldGroup key={cs.id} cs={cs} ctx={ctx} onConfirmed={setDone} />
          ))}
        </ul>
      )}
    </section>
  )
}

function ActivityView({ book, members }: { book: Book; members: Member[] }) {
  const feed = useChangeFeed(book.id)
  const held = useHeldChanges(book.id)
  const ctx: GroupContext = {
    bookId: book.id,
    timeZone: book.timezone,
    people: { me: book.me, members, book },
    readOnly: book.archived,
  }
  const items = feed.data?.pages.flatMap((p) => p.items).filter((c) => c.status !== 'held') ?? []
  const empty = feed.isSuccess && held.isSuccess && items.length === 0 && held.data.items.length === 0

  return (
    <div className="flex flex-col">
      <PageHeader title={t.title} backTo={routes.today(book.id)} />
      <p className="m-0 px-page pt-2 text-secondary text-ink-3">{t.intro}</p>
      {book.baseline && (
        <Link
          to={routes.compare(book.id, { from: book.baseline.snapshot_id })}
          className="flex min-h-target items-center self-start px-page text-[14px] font-semibold"
        >
          {t.compareFinal}
        </Link>
      )}
      {/* Both lists at once: 等确认 arriving after the feed would push it down the page. */}
      {firstLoad(feed) || firstLoad(held) ? (
        <ListSkeleton />
      ) : (
        <>
          <HeldSection ctx={ctx} />
          <FeedSection ctx={ctx} feed={feed} items={items} empty={empty} />
          <TrashSection bookId={book.id} timeZone={book.timezone} people={ctx.people} readOnly={book.archived} />
        </>
      )}
    </div>
  )
}

function FeedSection({
  ctx,
  feed,
  items,
  empty,
}: {
  ctx: GroupContext
  feed: ReturnType<typeof useChangeFeed>
  items: ChangeSet[]
  empty: boolean
}) {
  return (
    <section aria-label={t.title} className="flex flex-col gap-3 px-page pt-6">
      {feed.isError && <ErrorState error={feed.error} onRetry={() => feed.refetch()} />}
      {empty && <EmptyState message={t.empty} />}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col rounded-card border border-line bg-surface p-0">
          {items.map((cs) => (
            <ChangeGroup key={cs.id} cs={cs} ctx={ctx} />
          ))}
        </ul>
      )}
      {feed.hasNextPage && (
        <Button className="self-start" busy={feed.isFetchingNextPage} onClick={() => void feed.fetchNextPage()}>
          {feed.isFetchingNextPage ? t.loadingMore : t.loadMore}
        </Button>
      )}
      {!feed.hasNextPage && (feed.data?.pages.length ?? 0) > 1 && (
        <p className="m-0 text-secondary text-ink-3">{t.end}</p>
      )}
    </section>
  )
}
