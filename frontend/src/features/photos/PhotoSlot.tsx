import { lazy, Suspense, useState } from 'react'
import { useAttachment } from '@/api/attachments'
import type { PhotoTargetType, PhotoUploadFields } from '@/api/attachments.types'
import { useBook } from '@/api/books'
import { isApiError } from '@/api/errors'
import { usePhotoWrite } from '@/api/photos'
import type { Member } from '@/api/types'
import { Button, ConflictNotice, ErrorState, Skeleton, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useRemoveAttachment } from '@/features/attachments'
import { useUndo } from '@/features/ledger/useUndo'
import { useBookId } from '@/layouts/useBookId'
import { cn } from '@/lib/cn'
import { errorText, isConflict } from '@/lib/errors'
import { PhotoFigure } from './PhotoFigure'
import type { PhotoSheetConflict } from './PhotoSheet'

const PhotoSheet = lazy(() => import('./PhotoSheet'))

const t = copy.photos

export interface PhotoSlotProps {
  target: { type: PhotoTargetType; id: string }
  /** The day's, item's or book's photo field. */
  photoId: string | null
  /** The version of that day, item or book the person saw (If-Match). */
  targetVersion: number
  alt: string
  /** A stay or sight item. */
  isPlace?: boolean
  readOnly?: boolean
  /** Words for a book cover instead of a 配图. */
  cover?: boolean
  className?: string
}

function nameOf(id: unknown, me: string, members: Member[]): string | null {
  if (typeof id !== 'string') return null
  return id === me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? null)
}

/**
 * A 配图 where the design shows one (product design §8.6): the picture with its
 * credit, and 加 / 换 / 删 for anyone in the book. Nothing at all when there is
 * no picture and the book is read-only (ui.md §6: no empty slot).
 */
export function PhotoSlot(props: PhotoSlotProps) {
  const { target, photoId, targetVersion, alt, isPlace = false, readOnly = false, cover = false, className } = props
  const bookId = useBookId()
  const overview = useBook(bookId)
  const photo = useAttachment(bookId, photoId)
  const write = usePhotoWrite(bookId)
  const removal = useRemoveAttachment(bookId, t.toast.removed)
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const [open, setOpen] = useState(false)
  const [conflict, setConflict] = useState<PhotoSheetConflict | null>(null)
  const [error, setError] = useState<string | null>(null)
  const me = overview.data?.book.me ?? ''
  const members = overview.data?.members ?? []
  const locked = readOnly || Boolean(overview.data?.book.archived)
  const myName = members.find((m) => m.id === me)?.name ?? copy.common.you

  const openSheet = () => {
    setConflict(null)
    setError(null)
    setOpen(true)
  }
  const save = (file: File, fields: PhotoUploadFields, version = targetVersion) => {
    setConflict(null)
    setError(null)
    write.mutate(
      { kind: 'add', input: { file, fields, targetVersion: version } },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: t.toast.added, onUndo: undo(changeSetId) })
          setOpen(false)
        },
        onError: (err) => {
          const current = isApiError(err)
            ? (err.details.current as { version?: number; updated_by_member_id?: unknown })
            : null
          if (isConflict(err) && typeof current?.version === 'number')
            setConflict({ by: nameOf(current.updated_by_member_id, me, members), version: current.version })
          else setError(errorText(err))
        },
      },
    )
  }

  if (!photoId && locked) return null
  const words = cover
    ? { add: t.addCover, replace: t.replaceCover, remove: t.removeCover }
    : { add: t.add, replace: t.replace, remove: t.remove }
  return (
    <div className={cn('flex flex-col gap-1', className)}>
      {photoId && photo.isPending && <Skeleton className="h-40 w-full" />}
      {photoId && photo.isError && (
        <ErrorState title={t.loadFailed} error={photo.error} onRetry={() => void photo.refetch()} />
      )}
      {photo.isSuccess && photoId && <PhotoFigure bookId={bookId} photo={photo.data} alt={alt} />}
      {removal.conflict && (
        <ConflictNotice
          by={nameOf(removal.conflict.updated_by_member_id, me, members)}
          theirs={t.sheet.theirs}
          onUseTheirs={removal.reset}
          onUseMine={() => removal.conflict && removal.remove(removal.conflict)}
          mineLabel={words.remove}
          busy={removal.busy}
        />
      )}
      {removal.error && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {removal.error}
        </p>
      )}
      {!locked && (
        <div className="flex flex-wrap gap-x-4">
          <Button variant="link" onClick={openSheet}>
            {photoId ? words.replace : words.add}
          </Button>
          {photo.isSuccess && photoId && (
            <Button
              variant="link"
              className="text-removed"
              disabled={removal.busy}
              onClick={() => removal.remove(photo.data)}
            >
              {words.remove}
            </Button>
          )}
        </div>
      )}
      {open && (
        <Suspense fallback={null}>
          <PhotoSheet
            title={cover ? t.sheet.titleCover : photoId ? t.sheet.titleReplace : t.sheet.titleAdd}
            target={target}
            isPlace={isPlace}
            myName={myName}
            busy={write.isPending}
            error={error}
            conflict={conflict}
            onSubmit={save}
            onUseTheirs={() => setOpen(false)}
            onClose={() => setOpen(false)}
          />
        </Suspense>
      )}
    </div>
  )
}
