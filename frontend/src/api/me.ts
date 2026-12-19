import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authRequest, request, setCsrfToken } from './client'
import { isApiError } from './errors'
import { keys } from './keys'
import type { Me } from './types'

/** GET /me. Resolves to `null` when nobody is logged in (401). */
export async function fetchMe(): Promise<Me | null> {
  try {
    const { data } = await request<Me>('/me')
    setCsrfToken(data.csrf_token)
    return data
  } catch (err) {
    if (isApiError(err) && err.code === 'unauthenticated') return null
    throw err
  }
}

export function useMe() {
  return useQuery({ queryKey: keys.me, queryFn: fetchMe, staleTime: 5 * 60_000 })
}

/** `/auth/login?return_to=…` — a full-page navigation, not a fetch. */
export function loginUrl(returnTo: string = '/'): string {
  return `/auth/login?${new URLSearchParams({ return_to: returnTo }).toString()}`
}

/** POST /auth/dev-login — development only (architecture.md §5). */
export function useDevLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => authRequest<unknown>('/dev-login', { method: 'POST', body: { name } }),
    onSuccess: async () => {
      setCsrfToken(null)
      await qc.invalidateQueries()
    },
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => authRequest<unknown>('/logout', { method: 'POST' }),
    onSuccess: () => {
      setCsrfToken(null)
      qc.clear()
    },
  })
}
