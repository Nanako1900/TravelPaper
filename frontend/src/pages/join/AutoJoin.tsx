import { useEffect, useRef } from 'react'
import { Navigate } from 'react-router'
import { useAcceptInvite } from '@/api/invites'
import { routes } from '@/app/paths'
import { ErrorState } from '@/components/ui'
import { copy } from '@/copy'
import { CoverSkeleton } from './InviteStates'

/**
 * Nothing to claim: the visitor already chose to join on the cover, so join
 * under the account's name without asking again (product design §4.1 step 4).
 */
export function AutoJoin({ token }: { token: string }) {
  const accept = useAcceptInvite(token)
  const started = useRef(false)
  const { mutate } = accept

  useEffect(() => {
    if (started.current) return
    started.current = true
    mutate({})
  }, [mutate])

  if (accept.isSuccess) return <Navigate to={routes.today(accept.data.book_id)} replace />
  if (accept.isError) {
    return (
      <div className="px-page pt-16">
        <ErrorState error={accept.error} title={copy.join.claim.joinFailed} onRetry={() => accept.mutate({})} />
      </div>
    )
  }
  return <CoverSkeleton />
}
