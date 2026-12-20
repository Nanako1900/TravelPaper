import type { Attachment, Book, Member } from '@/api/types'
import { BottomSheet, Button, ConflictNotice } from '@/components/ui'
import { copy } from '@/copy'
import { AttachmentTile, AuthImage, isPdf } from '@/features/attachments'
import { formatTimestamp } from '@/lib/time'
import type { InboxActions } from './useInboxActions'

const t = copy.inbox.sheet

interface Props {
  book: Book
  members: Member[]
  attachment: Attachment
  actions: InboxActions
  onView: () => void
  onFileTo: () => void
  onNewExpense: () => void
  onClose: () => void
}

function byName(id: string, book: Book, members: Member[]): string | null {
  return id === book.me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/** One picture: big on top (tap for full screen), then 记成一笔账, 归到…, 删掉 (product design §8.2 自己填). */
export function InboxItemSheet(props: Props) {
  const { book, members, attachment: att, actions, onView, onFileTo, onNewExpense, onClose } = props
  const readOnly = book.archived
  const footer = readOnly ? undefined : (
    <div className="flex flex-wrap gap-2">
      <Button variant="primary" className="flex-1" disabled={actions.busy} onClick={onNewExpense}>
        {t.newExpense}
      </Button>
      <Button variant="accent-outline" disabled={actions.busy} onClick={onFileTo}>
        {t.fileTo}
      </Button>
      <Button className="text-removed" disabled={actions.busy} onClick={() => actions.remove(att, onClose)}>
        {t.delete}
      </Button>
    </div>
  )
  const conflict = actions.conflict
  return (
    <BottomSheet open onClose={onClose} title={t.title} footer={footer}>
      <div className="flex flex-col gap-3">
        {readOnly && <p className="m-0 text-secondary text-ink-3">{t.readOnly}</p>}
        {isPdf(att.mime) ? (
          <AttachmentTile bookId={book.id} attachment={att} onOpen={onView} className="mx-auto max-w-48" />
        ) : (
          <button type="button" onClick={onView} aria-label={t.viewLarge} className="block w-full rounded-control p-0">
            <AuthImage
              bookId={book.id}
              url={att.urls.content}
              alt={att.filename}
              className="max-h-[50vh] w-full rounded-control bg-muted object-contain"
              skeletonClassName="h-64"
            />
          </button>
        )}
        <p className="m-0 text-secondary text-ink-3">
          {copy.inbox.item(att.filename, copy.attachments.addedAt(formatTimestamp(att.created_at, book.timezone)))}
        </p>
        {conflict && (
          <ConflictNotice
            by={byName(conflict.theirs.updated_by_member_id, book, members)}
            theirs={t.theirs(conflict.theirs.role === 'inbox' ? t.stillInbox : t.filedAway)}
            onUseTheirs={() => {
              actions.reset()
              if (conflict.theirs.role !== 'inbox') onClose()
            }}
            onUseMine={() => actions.useMine(onClose)}
            mineLabel={conflict.kind === 'delete' ? t.delete : copy.error.useMine}
            busy={actions.busy}
          />
        )}
        {actions.error && (
          <p role="alert" className="m-0 text-secondary text-payable">
            {actions.error}
          </p>
        )}
      </div>
    </BottomSheet>
  )
}
