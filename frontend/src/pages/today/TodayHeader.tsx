import { useState } from 'react'
import { useInvite } from '@/api/books'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { AvatarStack, BottomSheet, Button, ButtonLink, ErrorState, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.today

export function TodayHeader({ book, members }: { book: Book; members: Member[] }) {
  const [inviteOpen, setInviteOpen] = useState(false)
  const active = members.filter((m) => m.status === 'active')
  return (
    <header className="flex items-center justify-between gap-3 px-page pt-4">
      <div className="flex min-w-0 flex-col gap-0.5">
        <div className="text-label tracking-[0.08em] text-ink-3">{t.eyebrow}</div>
        <div className="truncate text-[16px] font-semibold">{book.title}</div>
      </div>
      <div className="flex flex-none items-center gap-2.5">
        <AvatarStack members={active} />
        <ButtonLink to={routes.settings(book.id)} variant="link" aria-label={t.settingsLabel} className="px-1">
          {t.settings}
        </ButtonLink>
        {!book.archived && (
          <Button pill onClick={() => setInviteOpen(true)} className="font-medium">
            {t.invite}
          </Button>
        )}
      </div>
      <BottomSheet open={inviteOpen} onClose={() => setInviteOpen(false)} title={t.inviteSheet.title}>
        <InviteBody bookId={book.id} />
      </BottomSheet>
    </header>
  )
}

function InviteBody({ bookId }: { bookId: string }) {
  const invite = useInvite(bookId, true)
  const [copied, setCopied] = useState(false)
  if (invite.isPending) return <Skeleton className="h-20" />
  if (invite.isError) return <ErrorState error={invite.error} onRetry={() => void invite.refetch()} />
  const url = invite.data.url
  if (!invite.data.enabled || !url) return <p className="m-0 text-body text-ink-2">{t.inviteSheet.closed}</p>
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 text-[14px] leading-[22px] text-ink-2">{t.inviteSheet.body}</p>
      <div className="flex gap-2">
        <input
          readOnly
          value={url}
          aria-label={t.inviteSheet.title}
          className="min-h-target min-w-0 flex-1 rounded-control border border-line-strong bg-ground px-3 text-secondary"
        />
        <Button
          variant="primary"
          onClick={() => {
            void navigator.clipboard?.writeText(url).then(() => setCopied(true))
          }}
        >
          {copied ? copy.common.copied : copy.common.copy}
        </Button>
      </div>
    </div>
  )
}
