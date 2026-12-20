import { useInviteCover } from '@/api/invites'
import type { InviteCover } from '@/api/types'
import { loginUrl, useMe } from '@/api/me'
import { routes } from '@/app/paths'
import { BackLink, buttonClass, ButtonLink, ErrorState, LoadingRegion, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { DevLoginForm } from '@/features/auth/DevLoginForm'
import { cn } from '@/lib/cn'
import { InviteCoverCard } from './InviteCoverCard'
import { CoverSkeleton, InviteLoadError } from './InviteStates'
import { useInviteToken } from './useInviteToken'

const t = copy.join

/** /join/:token 邀请: the public cover and one button to log in and join. */
export function JoinPage() {
  const token = useInviteToken()
  const cover = useInviteCover(token)
  const me = useMe()

  if (cover.isPending) return <CoverSkeleton />
  if (cover.isError) return <InviteLoadError error={cover.error} onRetry={() => cover.refetch()} />

  return (
    <main className={cn('flex flex-1 flex-col justify-between gap-10 px-page pb-10', me.data ? 'pt-4' : 'pt-16')}>
      <div className="flex flex-col gap-8">
        {/* Signed in, 我的旅书 is one level up; a visitor who is not has nowhere else here. */}
        {me.data && <BackLink to={routes.home()}>{t.backHome}</BackLink>}
        <InviteCoverCard cover={cover.data} />
      </div>
      <JoinAction token={token} cover={cover.data} />
    </main>
  )
}

function JoinAction({ token, cover }: { token: string; cover: InviteCover }) {
  const me = useMe()

  if (me.isPending) {
    return (
      <LoadingRegion>
        <Skeleton className="h-11" />
      </LoadingRegion>
    )
  }
  if (me.isError) return <ErrorState error={me.error} onRetry={() => me.refetch()} />

  if (!me.data) {
    return (
      <div className="flex flex-col gap-3">
        {/* A full navigation: the backend sends the visitor to Nanako and back to the claim step. */}
        <a href={loginUrl(routes.claim(token))} className={buttonClass({ variant: 'primary', block: true })}>
          {t.loginAndJoin}
        </a>
        <p className="m-0 text-secondary text-ink-3">{t.loginNote}</p>
        {import.meta.env.DEV && <DevLoginForm />}
      </div>
    )
  }

  if (cover.my_book_id) {
    return (
      <div className="flex flex-col gap-3">
        <p className="m-0 text-body text-ink-2">{t.joinedNote}</p>
        <ButtonLink to={routes.today(cover.my_book_id)} variant="primary" block>
          {t.enter}
        </ButtonLink>
      </div>
    )
  }

  return (
    <ButtonLink to={routes.claim(token)} variant="primary" block>
      {t.join}
    </ButtonLink>
  )
}
