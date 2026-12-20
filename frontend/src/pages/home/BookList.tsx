import { lazy, Suspense, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { useBooks } from '@/api/books'
import { useLogout } from '@/api/me'
import { SESSION_START } from '@/app/localCache/freshness'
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
import { readLeftBook } from '@/features/ledger/leftBook'
import { useOutboxSummary } from '@/lib/outboxSummary'
import { daysBetween, formatDateSpan } from '@/lib/time'

// Rare (only within 7 days of deleting a book), and it brings the settings API: its own chunk.
const DeletedBooks = lazy(() => import('./DeletedBooks').then((m) => ({ default: m.DeletedBooks })))
// Only when some of my unsent expenses belong to a book I can no longer open: its own chunk.
const UnreachableOutbox = lazy(() => import('./UnreachableOutbox').then((m) => ({ default: m.UnreachableOutbox })))
// Only right after leaving a book with a 已转 in flight: its own chunk too.
const LeftMarks = lazy(() => import('./LeftMarks').then((m) => ({ default: m.LeftMarks })))

const t = copy.home

export function BookList({ me }: { me: Me }) {
  const books = useBooks()
  const logout = useLogout()
  const navigate = useNavigate()
  const left = readLeftBook(useLocation().state)
  // Unsent expenses (features/outbox) are lost on logout: say how many and ask first.
  const [unsent, setUnsent] = useState(0)
  const outbox = () => import('@/features/outbox/ops')
  const leave = () =>
    logout.mutate(undefined, {
      onSuccess: () => {
        void outbox().then((m) => m.discardOwner(me.id))
        void navigate(routes.home(), { replace: true })
      },
    })
  const signOut = () =>
    void outbox()
      .then((m) => m.countOwner(me.id))
      .catch(() => 0)
      .then((n) => (n > 0 ? setUnsent(n) : leave()))
  const all = books.data?.items ?? []
  const deleted = all.filter((b) => b.deleted_at)
  const live = all.filter((b) => !b.deleted_at)
  // Only from an answer of this launch: a copy kept on the phone may miss a book I joined since.
  const known = books.isSuccess && books.dataUpdatedAt >= SESSION_START
  const unsentAnywhere = useOutboxSummary().count > 0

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
            {/* One card of a book's height: most people have one trip going. */}
            <Skeleton className="h-[123px] rounded-card" />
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
      {left && (
        <Suspense fallback={null}>
          <LeftMarks left={left} />
        </Suspense>
      )}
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
      {known && unsentAnywhere && (
        // Last before 退出登录 (which sits at the bottom), so nothing above moves when it comes in.
        <Suspense fallback={null}>
          <UnreachableOutbox
            openable={live.map((b) => b.id)}
            titles={Object.fromEntries(all.map((b) => [b.id, b.title]))}
          />
        </Suspense>
      )}
      <div className="mt-auto px-page">
        {unsent > 0 ? (
          <div role="alert" className="flex flex-col gap-2 rounded-card border border-line bg-surface p-card">
            <p className="m-0 text-body text-payable">{copy.offline.logout.warn(unsent)}</p>
            <div className="flex gap-2">
              <Button onClick={() => setUnsent(0)}>{copy.offline.logout.cancel}</Button>
              <Button variant="link" className="text-removed" onClick={leave} disabled={logout.isPending}>
                {copy.offline.logout.confirm}
              </Button>
            </div>
          </div>
        ) : (
          <Button variant="link" onClick={signOut} disabled={logout.isPending}>
            {t.logout}
          </Button>
        )}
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
