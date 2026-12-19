import { useMe } from '@/api/me'
import { ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { BookList } from './BookList'
import { LoggedOut } from './LoggedOut'

/** `/` 我的旅书: the login entry when logged out, the list of books when in. */
export function HomePage() {
  const me = useMe()

  if (me.isPending) {
    return (
      <LoadingRegion>
        <div className="flex flex-col gap-3 px-page pt-8">
          <Skeleton className="h-8 w-32" />
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
        </div>
      </LoadingRegion>
    )
  }
  if (me.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={me.error} onRetry={() => void me.refetch()} />
      </div>
    )
  }
  return me.data ? <BookList me={me.data} /> : <LoggedOut />
}
