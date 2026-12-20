import { useBook, useNamedMembers } from '@/api/books'
import { routes } from '@/app/paths'
import { ErrorState, LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { ArchiveSection, DeleteSection } from './ArchiveDeleteSection'
import { BookNameSection } from './BookNameSection'
import { InviteSection } from './InviteSection'
import { MembersSection } from './MembersSection'
import { useSettingsActions } from './useSettingsActions'

const t = copy.settings

/** /b/:bookId/settings 这本书: name, people, invite link, archive, delete. Plain on purpose. */
export function SettingsPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const actions = useSettingsActions(bookId)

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
  if (!overview.data) {
    return (
      <div className="flex flex-col pb-6">
        <PageHeader
          title={t.title}
          eyebrow={<Skeleton className="my-0.5 h-3.5 w-20" />}
          backTo={routes.today(bookId)}
        />
        <LoadingRegion>
          <div className="flex flex-col gap-3 px-page pt-6">
            <Skeleton className="h-6 w-12" />
            <Skeleton className="h-[124px] rounded-card" />
            <Skeleton className="mt-3 h-6 w-16" />
            <Skeleton className="h-[220px] rounded-card" />
          </div>
        </LoadingRegion>
      </div>
    )
  }
  const { book } = overview.data
  return (
    <div className="flex flex-col pb-6">
      <PageHeader title={t.title} eyebrow={book.title} backTo={routes.today(book.id)} />
      <BookNameSection book={book} members={members} actions={actions} />
      <MembersSection book={book} members={members} actions={actions} />
      <InviteSection book={book} actions={actions} />
      <ArchiveSection book={book} members={members} actions={actions} />
      {!book.archived && <DeleteSection book={book} members={members} actions={actions} />}
    </div>
  )
}
