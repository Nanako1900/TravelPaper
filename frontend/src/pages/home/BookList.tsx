import { lazy, Suspense } from 'react'
import { Link, useNavigate } from 'react-router'
import { useBooks } from '@/api/books'
import { useLogout } from '@/api/me'
import type { BookListEntry, Me } from '@/api/types'
import { routes } from '@/app/paths'
import {
  AvatarStack,
  Button,
  ButtonLink,
  EmptyState,
  ErrorState,
  LoadingRegion,
  PageHeader,
  Skeleton,
  StatusTag,
} from '@/components/ui'
import { copy } from '@/copy'
import { daysBetween, formatDateSpan } from '@/lib/time'

// Rare (only within 7 days of deleting a book), and it brings the settings API: its own chunk.
const DeletedBooks = lazy(() => import('./DeletedBooks').then((m) => ({ default: m.DeletedBooks })))

const t = copy.home

export function BookList({ me }: { me: Me }) {
  const books = useBooks()
  const logout = useLogout()
  const navigate = useNavigate()
  const signOut = () => logout.mutate(undefined, { onSuccess: () => void navigate(routes.home(), { replace: true }) })
  const all = books.data?.items ?? []
  const deleted = all.filter((b) => b.deleted_at)
  const live = all.filter((b) => !b.deleted_at)

  return (
    <main className="flex flex-1 flex-col gap-4 pb-10">
      <PageHeader
        eyebrow={t.greeting(me.display_name)}
        title={t.title}
        action={
          <ButtonLink to={routes.newBook()} variant="primary" pill>
            {t.newBook}
          </ButtonLink>
        }
      />
      <div className="flex flex-col gap-gap px-page">
        {books.isPending && (
          <LoadingRegion>
            <div className="flex flex-col gap-gap">
              <Skeleton className="h-[104px]" />
              <Skeleton className="h-[104px]" />
            </div>
          </LoadingRegion>
        )}
        {books.isError && <ErrorState error={books.error} onRetry={() => books.refetch()} />}
        {books.data && live.length === 0 && <EmptyState message={t.empty} />}
        {live.length > 0 && (
          <ul className="m-0 flex list-none flex-col gap-gap p-0">
            {live.map((b) => (
              <li key={b.id}>
                <BookCard book={b} />
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="px-page">
        <Link
          to={routes.connectAi()}
          className="flex flex-col gap-1 rounded-card border border-line bg-surface p-card text-ink no-underline hover:border-line-strong hover:text-ink"
        >
          <span className="text-body font-bold">{t.connectAi.title}</span>
          <span className="text-secondary text-ink-3">{t.connectAi.hint}</span>
        </Link>
      </div>
      {deleted.length > 0 && (
        <Suspense fallback={null}>
          <DeletedBooks books={deleted} />
        </Suspense>
      )}
      <div className="mt-auto px-page">
        <Button variant="link" onClick={signOut} disabled={logout.isPending}>
          {t.logout}
        </Button>
      </div>
    </main>
  )
}

function BookCard({ book }: { book: BookListEntry }) {
  const days = daysBetween(book.start_date, book.end_date) + 1
  return (
    <Link
      to={routes.today(book.id)}
      className="flex flex-col gap-3 rounded-card border border-line bg-surface p-card text-ink no-underline hover:border-line-strong hover:text-ink"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-section font-bold">{book.title}</span>
          <span className="tabular text-secondary text-ink-3">
            {formatDateSpan(book.start_date, book.end_date)} · {t.daysCount(days)}
          </span>
        </div>
        {book.pending_deletion ? (
          <StatusTag tone="attention">{t.pendingDeletion}</StatusTag>
        ) : book.archived ? (
          <StatusTag tone="neutral">{t.archived}</StatusTag>
        ) : (
          <StatusTag tone="neutral">{copy.phase[book.phase]}</StatusTag>
        )}
      </div>
      <AvatarStack members={book.members} />
    </Link>
  )
}
