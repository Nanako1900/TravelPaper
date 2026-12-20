import { QueryCache, QueryClient } from '@tanstack/react-query'
import { isApiError } from '@/api/errors'
import { keys } from '@/api/keys'

/** Never retry answers that will not change by retrying (4xx); retry network/5xx once. */
function shouldRetry(failureCount: number, error: unknown): boolean {
  if (isApiError(error) && error.status >= 400 && error.status < 500) return false
  return failureCount < 1
}

/**
 * How long an answer nobody is looking at stays in memory. It is also what the
 * local cache can keep (app/localCache): an answer dropped from memory is not
 * written again, so this is at least a day.
 */
export const GC_TIME = 24 * 60 * 60_000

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
      queries: { retry: shouldRetry, staleTime: 30_000, gcTime: GC_TIME, refetchOnWindowFocus: true },
      mutations: { retry: false },
    },
  })
  return client
}
