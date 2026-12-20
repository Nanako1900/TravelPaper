import { lazy, Suspense, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router'
import { useMe } from '@/api/me'
import { ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { BookList } from './BookList'
import { LoggedOut } from './LoggedOut'

const LoginErrorNote = lazy(() => import('./LoginErrorNote').then((m) => ({ default: m.LoginErrorNote })))

/** The query parameter the login callback adds to `/` after a failed Nanako login (openapi loginCallback). */
const LOGIN_ERROR = 'login_error'

/**
 * A failed login lands on `/?login_error=<code>`: keep the code to say what
 * happened, once, and take it out of the address so a reload or a shared link
 * does not say it again.
 */
function useLoginError(): string | null {
  const [params, setParams] = useSearchParams()
  const code = params.get(LOGIN_ERROR)
  const [kept] = useState(code)
  useEffect(() => {
    if (code === null) return
    setParams(
      (p) => {
        p.delete(LOGIN_ERROR)
        return p
      },
      { replace: true },
    )
  }, [code, setParams])
  return kept
}

/** `/` 我的旅书: the login entry when logged out, the list of books when in. */
export function HomePage() {
  const me = useMe()
  const loginError = useLoginError()
  const note = loginError !== null && (
    <Suspense fallback={null}>
      <LoginErrorNote code={loginError} />
    </Suspense>
  )

  if (me.isPending) {
    return (
      // Shaped like the list: greeting and title with 开一本, a book, the 连接 AI card.
      <LoadingRegion>
        <div className="flex items-start justify-between gap-3 px-page pt-4">
          <div className="flex flex-col gap-2">
            <Skeleton className="h-[13px] w-20" />
            <Skeleton className="h-7 w-28" />
          </div>
          <Skeleton className="h-target w-[76px] rounded-control" />
        </div>
        <div className="flex flex-col gap-4 px-page pt-4">
          <Skeleton className="h-[123px] rounded-card" />
          <Skeleton className="h-[97px] rounded-card" />
        </div>
      </LoadingRegion>
    )
  }
  if (me.isError) {
    return (
      <div className="px-page pt-8">
        <ErrorState error={me.error} onRetry={() => me.refetch()} />
      </div>
    )
  }
  return (
    <>
      {note}
      {me.data ? <BookList me={me.data} /> : <LoggedOut />}
    </>
  )
}
