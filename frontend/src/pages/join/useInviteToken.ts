import { useParams } from 'react-router'

/** The `:token` of /join/:token and /join/:token/claim. */
export function useInviteToken(): string {
  return useParams().token ?? ''
}
