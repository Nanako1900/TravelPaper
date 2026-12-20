import { QueryCache, QueryClient } from '@tanstack/react-query'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'

/**
 * Never retry answers that will not change by retrying (4xx); retry 5xx once.
 * No answer at all (`network`): keep trying, slower and slower, so a page
 * showing the copy on this device keeps it instead of turning into an error
 * (TanStack pauses the retries while the app is in the background or the
 * browser is offline). README "Offline".
 */
export function shouldRetry(failureCount: number, error: unknown): boolean {
  if (isApiError(error) && error.code === 'network') return true
  if (isApiError(error) && error.status >= 400 && error.status < 500) return false
  return failureCount < 1
}

/** 1 s, 2 s, 4 s … at most 30 s between tries. */
export const retryDelay = (failureCount: number) => Math.min(1000 * 2 ** failureCount, 30_000)

/**
 * How long an answer nobody is looking at stays in memory. It is also what the
 * local cache can keep (app/localCache): an answer dropped from memory is not
 * written again, so it is as long as the copy itself lives (7 days) — a trip
 * spent offline for days must not lose the days nobody opened.
 */
export const GC_TIME = 7 * 24 * 60 * 60_000

export function createQueryClient(): QueryClient {
  // Any read answered "not logged in": ask who is logged in, so the local
  // cache (app/localCache) drops the previous person's answers at once.
  const queryCache = new QueryCache({
    onError: (error) => {
      if (isApiError(error) && error.code === 'unauthenticated')
        void client.invalidateQueries({ queryKey: keys.me, exact: true })
    },
  })
  const client: QueryClient = new QueryClient({
    queryCache,
    defaultOptions: {
      queries: { retry: shouldRetry, retryDelay, staleTime: 30_000, gcTime: GC_TIME, refetchOnWindowFocus: true },
      // A write never waits for the network to come back on its own: it fails at once and says so
      // (lib/errors). Only 记一笔 is kept for later, by the outbox (features/outbox).
      mutations: { retry: false, networkMode: 'always' },
    },
  })
  return client
}
