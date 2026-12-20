import type { AttachmentTarget } from '@/api/attachments.types'
import { useBook, useNamedMembers } from '@/api/books'
import type { Attachment, Member } from '@/api/types'
import { Button, ConflictNotice, ErrorState, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { AttachmentTile } from './AttachmentTile'
import { FilePickers } from './FilePickers'
import { UploadList } from './UploadList'
import { useAttachmentList } from './useAttachmentList'
import { useOpenAttachment } from './useOpenAttachment'
import { useRemoveAttachment } from './useRemoveAttachment'
import { useUploads } from './useUploads'

const t = copy.attachments

interface Props {
  target: AttachmentTarget
  /**
   * The entity's `attachment_ids` as last read (Expense, Item; Booking leaves
   * it out when there is none). The files are read one by one from these.
   */
  attachmentIds: readonly string[] | undefined
  /** Archived book, or a view that may not write. */
  readOnly?: boolean
  /** A personal expense: its receipt only its owner sees (product design §6.6). */
  personal?: boolean
}

function byName(id: string, me: string, members: Member[]): string | null {
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/**
 * The files on an expense, a booking or an itinerary item (product design
 * §8.4): thumbnails, add (camera or files), view, remove with 撤回.
 */
export function Attachments({ target, attachmentIds, readOnly = false, personal = false }: Props) {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const list = useAttachmentList(bookId, attachmentIds)
  const uploads = useUploads(bookId, { target, onUploaded: (a) => list.add(a.id) })
  const viewer = useOpenAttachment(bookId)
  const removal = useRemoveAttachment(bookId)
  const locked = readOnly || Boolean(overview.data?.book.archived)
  const heading = target.type === 'expense' ? t.headingReceipt : t.heading
  const headingId = `att-${target.type}-${target.id}`
  const me = overview.data?.book.me ?? ''
  const members = useNamedMembers(bookId, overview.data?.members)

  const tile = (a: Attachment) => (
    <li key={a.id} className="flex flex-col gap-1">
      <AttachmentTile bookId={bookId} attachment={a} onOpen={() => viewer.open(a)} />
      {!locked && (
        <Button
          variant="link"
          className="justify-center text-removed"
          aria-label={t.removeNamed(a.filename)}
          disabled={removal.busy}
          onClick={() => removal.remove(a)}
        >
          {t.remove}
        </Button>
      )}
    </li>
  )

  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-2">
      <h3 id={headingId} className="m-0 text-[15px] font-semibold">
        {heading}
      </h3>
      {list.isPending && <Skeleton className="h-20 w-20" />}
      {list.error && <ErrorState title={t.loadFailed} error={list.error} onRetry={list.retry} />}
      {!list.isPending && !list.error && list.items.length === 0 && (
        <p className="m-0 text-secondary text-ink-3">{t.none}</p>
      )}
      {list.items.length > 0 && (
        <ul className="m-0 grid list-none grid-cols-3 gap-2 p-0 min-[420px]:grid-cols-4">{list.items.map(tile)}</ul>
      )}
      {removal.conflict && (
        <ConflictNotice
          by={byName(removal.conflict.updated_by_member_id, me, members)}
          theirs={removal.conflict.filename}
          onUseTheirs={removal.reset}
          onUseMine={() => removal.conflict && removal.remove(removal.conflict)}
          mineLabel={t.remove}
          busy={removal.busy}
        />
      )}
      {removal.error && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {removal.error}
        </p>
      )}
      {!locked && (
        <>
          <FilePickers onFiles={uploads.add} />
          <p className="m-0 text-label text-ink-3">{personal ? t.privateHint : t.sharedHint}</p>
          <UploadList uploads={uploads} />
        </>
      )}
      {viewer.element}
    </section>
  )
}
