import { useInviteCover, type InviteCoverView } from '@/api/invites'
import { loginUrl, useMe } from '@/api/me'
import { routes } from '@/app/paths'
import { buttonClass, ButtonLink, ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { DevLoginForm } from '@/pages/home/DevLoginForm'
import { InviteCoverCard } from './InviteCoverCard'
import { CoverSkeleton, InviteLoadError } from './InviteStates'
import { joinRoutes, useInviteToken } from './joinPaths'

const t = copy.join

/** /join/:token 邀请: the public cover and one button to log in and join. */
export function JoinPage() {
  const token = useInviteToken()
  const cover = useInviteCover(token)

  if (cover.isPending) return <CoverSkeleton />
  if (cover.isError) return <InviteLoadError error={cover.error} onRetry={() => void cover.refetch()} />

  return (
    <main className="flex flex-1 flex-col justify-between gap-10 px-page pb-10 pt-16">
      <InviteCoverCard cover={cover.data} />
      <JoinAction token={token} cover={cover.data} />
    </main>
  )
}

function JoinAction({ token, cover }: { token: string; cover: InviteCoverView }) {
  const me = useMe()

  if (me.isPending) {
    return (
      <LoadingRegion>
        <Skeleton className="h-11" />
      </LoadingRegion>
    )
  }
  if (me.isError) return <ErrorState error={me.error} onRetry={() => void me.refetch()} />

  if (!me.data) {
    return (
      <div className="flex flex-col gap-3">
        {/* A full navigation: the backend sends the visitor to Nanako and back to the claim step. */}
        <a href={loginUrl(joinRoutes.claim(token))} className={buttonClass({ variant: 'primary', block: true })}>
          {t.loginAndJoin}
        </a>
        <p className="m-0 text-secondary text-ink-3">{t.loginNote}</p>
        {import.meta.env.DEV && <DevLoginForm />}
      </div>
    )
  }

  if (cover.joined && cover.book_id) {
    return (
      <div className="flex flex-col gap-3">
        <p className="m-0 text-body text-ink-2">{t.joinedNote}</p>
        <ButtonLink to={routes.today(cover.book_id)} variant="primary" block>
          {t.enter}
        </ButtonLink>
      </div>
    )
  }

  return (
    <ButtonLink to={joinRoutes.claim(token)} variant="primary" block>
      {t.join}
    </ButtonLink>
  )
}
