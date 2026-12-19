import { useState } from 'react'
import { useInvite } from '@/api/books'
import type { Book } from '@/api/types'
import { Button, ErrorState, SectionHeading, Skeleton, Switch } from '@/components/ui'
import { copy } from '@/copy'
import type { SettingsActions } from './useSettingsActions'

const t = copy.settings.invite
const KEY = 'invite'

/** 邀请链接: on, off, or a new one (PUT /invite with `enabled` and `rotate`; not versioned). */
export function InviteSection({ book, actions }: { book: Book; actions: SettingsActions }) {
  const invite = useInvite(book.id, true)
  const [copied, setCopied] = useState(false)
  const busy = actions.pendingKey === KEY
  const set = (enabled: boolean, rotate = false) =>
    actions.run(
      { kind: 'invite', enabled, rotate },
      { key: KEY, done: rotate ? t.rotated : enabled ? t.opened : t.closed, onDone: () => setCopied(false) },
    )
  return (
    <section aria-labelledby="invite-h" className="flex flex-col gap-3 px-page pt-7">
      <SectionHeading id="invite-h">{t.heading}</SectionHeading>
      {invite.isPending && <Skeleton className="h-[88px]" />}
      {invite.isError && <ErrorState error={invite.error} onRetry={() => void invite.refetch()} />}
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
              <div className="flex gap-2">
                <input
                  readOnly
                  value={invite.data.url}
                  aria-label={t.url}
                  className="min-h-target min-w-0 flex-1 rounded-control border border-line-strong bg-ground px-3 text-secondary"
                />
                <Button
                  onClick={() => {
                    const url = invite.data.url ?? ''
                    void navigator.clipboard?.writeText(url).then(() => setCopied(true))
                  }}
                >
                  {copied ? copy.common.copied : copy.common.copy}
                </Button>
              </div>
              {!book.archived && (
                <div className="flex flex-wrap items-center gap-2">
                  <Button disabled={busy} onClick={() => set(true, true)}>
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
