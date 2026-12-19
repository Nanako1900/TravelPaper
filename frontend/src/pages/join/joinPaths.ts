import { useParams } from 'react-router'

/**
 * Builders for the two invite routes. `app/paths.ts` has their patterns but no
 * builders yet; these mirror its style so links are never hand-built in pages.
 * (Reported to the PM: move into `routes` in paths.ts.)
 */
export const joinRoutes = {
  join: (token: string) => `/join/${encodeURIComponent(token)}`,
  claim: (token: string) => `/join/${encodeURIComponent(token)}/claim`,
}

export function useInviteToken(): string {
  return useParams().token ?? ''
}
