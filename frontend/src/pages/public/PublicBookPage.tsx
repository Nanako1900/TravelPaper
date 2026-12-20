import { useParams } from 'react-router'
import { usePublicBook } from '@/api/share'
import { ErrorState } from '@/components/ui'
import { copy } from '@/copy'
import { ReaderSkeleton } from '@/features/book/ReaderSkeleton'
import { ReadingView } from '@/features/book/ReadingView'
import { errorCode } from '@/lib/errors'
import { formatMonthDay, timestampDate } from '@/lib/time'

const p = copy.book.public

/** No search engine may index a shared trip (product design §7.5). React hoists these into <head>. */
function HeadTags({ title }: { title: string }) {
  return (
    <>
      <meta name="robots" content="noindex, nofollow" />
      <meta name="referrer" content="no-referrer" />
      <title>{title}</title>
    </>
  )
}

/** Off, rotated, expired and never-existed look exactly the same (the server answers 404 for all). */
function LinkGone() {
  return (
    <div className="flex flex-col gap-3 px-page pt-10">
      <h1 className="m-0 font-serif text-title font-bold">{p.notFound}</h1>
      <p className="m-0 text-ink-2">{p.notFoundBody}</p>
    </div>
  )
}

/**
 * 只读页面 /s/:token — no login, no app chrome, nothing but
 * GET /public/books/{token} (architecture §4.2: the server filters).
 */
export function PublicBookPage() {
  const token = useParams().token ?? ''
  const q = usePublicBook(token)

  if (q.error) {
    return (
      <main className="flex flex-1 flex-col">
        <HeadTags title={copy.common.appName} />
        {errorCode(q.error) === 'not_found' ? (
          <LinkGone />
        ) : errorCode(q.error) === 'rate_limited' ? (
          <div className="flex flex-col gap-3 px-page pt-10">
            <p role="alert" className="m-0 text-ink-2">
              {p.rateLimited}
            </p>
          </div>
        ) : (
          <div className="px-page pt-10">
            <ErrorState error={q.error} onRetry={() => q.refetch()} />
          </div>
        )}
      </main>
    )
  }
  if (!q.data) {
    return (
      <main className="flex flex-1 flex-col">
        <HeadTags title={copy.common.appName} />
        <ReaderSkeleton withActions={false} />
      </main>
    )
  }
  const book = q.data
  const finalNote =
    book.mode === 'final' && book.final_set_at ? (
      <p className="m-0 text-secondary text-ink-3">
        {p.final(formatMonthDay(timestampDate(book.final_set_at, book.timezone)))}
      </p>
    ) : null
  return (
    <main className="flex flex-1 flex-col">
      <HeadTags title={p.pageTitle(book.title)} />
      <ReadingView book={book} coverExtra={finalNote} />
      <footer className="px-page pb-8 text-label text-ink-3">{p.footer}</footer>
    </main>
  )
}
