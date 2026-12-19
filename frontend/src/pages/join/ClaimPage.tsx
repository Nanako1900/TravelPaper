import { useState } from 'react'
import { Navigate } from 'react-router'
import { useInviteCover } from '@/api/invites'
import { useMe } from '@/api/me'
import { routes } from '@/app/paths'
import { ErrorState } from '@/components/ui'
import { AutoJoin } from './AutoJoin'
import { ClaimForm } from './ClaimForm'
import { CoverSkeleton, InviteLoadError } from './InviteStates'
import { joinRoutes, useInviteToken } from './joinPaths'

/**
 * /join/:token/claim 认领名字. Where the login comes back to.
 *  - not logged in        → back to the cover
 *  - already in the book  → straight to the book
 *  - nothing to claim     → join under the account's name, then the book
 *                           (only on arrival: if the last name is taken while
 *                           the visitor is choosing, they still choose)
 *  - otherwise            → "你是哪一位？"
 */
export function ClaimPage() {
  const token = useInviteToken()
  const me = useMe()
  const cover = useInviteCover(token)
  const [raced, setRaced] = useState(false)

  if (me.isPending) return <CoverSkeleton />
  if (me.isError) {
    return (
      <div className="px-page pt-16">
        <ErrorState error={me.error} onRetry={() => void me.refetch()} />
      </div>
    )
  }
  if (!me.data) return <Navigate to={joinRoutes.join(token)} replace />
  if (cover.isPending) return <CoverSkeleton />
  if (cover.isError) return <InviteLoadError error={cover.error} onRetry={() => void cover.refetch()} />

  const data = cover.data
  if (data.joined && data.book_id) return <Navigate to={routes.today(data.book_id)} replace />
  if (data.unclaimed.length === 0 && !raced) return <AutoJoin token={token} />
  const onTaken = () => {
    setRaced(true)
    void cover.refetch()
  }
  return <ClaimForm token={token} cover={data} me={me.data} onTaken={onTaken} />
}
