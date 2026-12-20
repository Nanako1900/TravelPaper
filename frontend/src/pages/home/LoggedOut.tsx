import { loginUrl } from '@/api/me'
import { buttonClass } from '@/components/ui'
import { copy } from '@/copy'
import { DevLoginForm } from '@/features/auth/DevLoginForm'
import { useOutboxSummary } from '@/lib/outboxSummary'

const t = copy.home.loggedOut

export function LoggedOut() {
  // Someone's expenses wait on this phone: say so, without whose or how many (features/outbox).
  const waiting = useOutboxSummary().othersWaiting
  return (
    <main className="flex flex-1 flex-col justify-between gap-10 px-page pb-10 pt-16">
      <div className="flex flex-col gap-4">
        <div className="text-label tracking-[0.08em] text-ink-3">{copy.common.appName}</div>
        <h1 className="m-0 text-display font-bold tracking-[-0.01em]">{t.lead}</h1>
        <p className="m-0 text-body text-ink-2">{t.body}</p>
        {waiting && <p className="m-0 text-secondary text-attention">{copy.offline.loggedOutPending}</p>}
      </div>
      <div className="flex flex-col gap-6">
        {/* A full navigation: the backend redirects to Nanako and back. */}
        <a href={loginUrl('/')} className={buttonClass({ variant: 'primary', block: true })}>
          {t.login}
        </a>
        {import.meta.env.DEV && <DevLoginForm />}
      </div>
    </main>
  )
}
