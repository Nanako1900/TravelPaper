import { isApiError } from '@/api/errors'
import { routes } from '@/app/paths'
import { ButtonLink, ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.join.closed

/** Shaped like the cover: eyebrow, invited-by line, title, dates, avatars, button. */
export function CoverSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page pt-16">
        <Skeleton className="h-4 w-12" />
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-8 w-56" />
        <Skeleton className="h-5 w-48" />
        <Skeleton className="h-8 w-32" />
        <Skeleton className="mt-8 h-11" />
      </div>
    </LoadingRegion>
  )
}

/** A closed or unknown invite (404), or any other failure with 重试. */
export function InviteLoadError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  if (isApiError(error) && error.code === 'not_found') return <InviteClosed />
  return (
    <div className="px-page pt-16">
      <ErrorState error={error} onRetry={onRetry} />
    </div>
  )
}

function InviteClosed() {
  return (
    <main className="flex flex-col gap-4 px-page pt-16">
      <div className="text-label tracking-[0.08em] text-ink-3">{copy.common.appName}</div>
      <h1 className="m-0 text-title font-bold">{t.title}</h1>
      <p className="m-0 text-body text-ink-2">{t.body}</p>
      <ButtonLink to={routes.home()} variant="primary" block className="mt-4">
        {t.home}
      </ButtonLink>
    </main>
  )
}
