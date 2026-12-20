import { useInvite } from '@/api/books'
import { BottomSheet, ErrorState, ShareLink, Skeleton } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.today

/** 邀请同行人: the book's invite link to share. Its own chunk (it brings the sheet code), loaded on first open. */
export function InviteSheet({ bookId, onClose }: { bookId: string; onClose: () => void }) {
  return (
    <BottomSheet open onClose={onClose} title={t.inviteSheet.title}>
      <InviteBody bookId={bookId} />
    </BottomSheet>
  )
}

function InviteBody({ bookId }: { bookId: string }) {
  const invite = useInvite(bookId, true)
  if (invite.isPending) return <Skeleton className="h-20" />
  if (invite.isError) return <ErrorState error={invite.error} onRetry={() => invite.refetch()} />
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
      </div>
      <ShareLink url={url} title={t.inviteSheet.title} primary />
    </div>
  )
}
