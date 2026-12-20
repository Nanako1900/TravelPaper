import { useInvite } from '@/api/books'
import type { Book } from '@/api/types'
import { Button, ErrorState, SectionHeading, ShareLink, Skeleton, Switch } from '@/components/ui'
import { copy } from '@/copy'
import type { SettingsActions } from './useSettingsActions'

const t = copy.settings.invite
const KEY = 'invite'

/** 邀请链接: on, off, or a new one (PUT /invite with `enabled` and `rotate`; not versioned). */
export function InviteSection({ book, actions }: { book: Book; actions: SettingsActions }) {
  const invite = useInvite(book.id, true)
  const busy = actions.pendingKey === KEY
  const set = (enabled: boolean, rotate = false) =>
    actions.run(
      { kind: 'invite', enabled, rotate },
      { key: KEY, done: rotate ? t.rotated : enabled ? t.opened : t.closed },
    )
  return (
    <section aria-labelledby="invite-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="invite-h">{t.heading}</SectionHeading>
      {invite.isPending && <Skeleton className="h-[88px]" />}
      {invite.isError && <ErrorState error={invite.error} onRetry={() => invite.refetch()} />}
      {invite.data && (
        <div className="flex flex-col gap-3 rounded-card border border-line bg-surface p-card">
          <Switch
            checked={invite.data.enabled}
            onChange={(next) => set(next)}
            label={t.switch}
            description={invite.data.enabled ? t.on : t.off}
            disabled={book.archived || busy}
          />
          {invite.data.enabled && invite.data.url && (
            <>
              <input
                readOnly
                value={invite.data.url}
                aria-label={t.url}
                onFocus={(e) => e.currentTarget.select()}
                className="min-h-target min-w-0 rounded-control border border-line-strong bg-ground px-3 text-secondary"
              />
              <ShareLink url={invite.data.url} title={t.heading} />
              {!book.archived && (
                <div className="flex flex-wrap items-center gap-2">
                  <Button busy={busy} onClick={() => set(true, true)}>
                    {t.rotate}
                  </Button>
                  <span className="text-label text-ink-3">{t.rotateHint}</span>
                </div>
              )}
            </>
          )}
        </div>
      )}
    </section>
  )
}
